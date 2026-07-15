// Package scheduler runs scheduled certificate scans and performs daily
// alert evaluation independently of scan activity.
package scheduler

import (
	"context"
	"math/rand"
	"sync"
	"time"

	log "github.com/sirupsen/logrus"
	"go.mongodb.org/mongo-driver/bson/primitive"
	mongodriver "go.mongodb.org/mongo-driver/mongo"

	"sage/internal/alerting"
	"sage/internal/config"
	"sage/internal/database"
	"sage/internal/models"
	"sage/internal/scanner"
)

// Scheduler runs due scheduled scans on a ticker and evaluates certificate
// expiry alerts daily.
type Scheduler struct {
	schedRepo     *database.ScheduleRepository
	exclusionRepo *database.ExclusionRepository
	scanner       *scanner.Scanner
	alerter       *alerting.Alerter
	db            *mongodriver.Client
	cfg           *config.Config
	mu            sync.Mutex
	stop          chan struct{}
}

// New creates a Scheduler wired to the given repositories, scanner, alerter,
// and database client.
func New(schedRepo *database.ScheduleRepository, exclusionRepo *database.ExclusionRepository, sc *scanner.Scanner, alerter *alerting.Alerter, db *mongodriver.Client, cfg *config.Config) *Scheduler {
	return &Scheduler{
		schedRepo:     schedRepo,
		exclusionRepo: exclusionRepo,
		scanner:       sc,
		alerter:       alerter,
		db:            db,
		cfg:           cfg,
		stop:          make(chan struct{}),
	}
}

// Start begins the scheduler loop. It checks for due schedules every 30 seconds
// and launches the daily alert evaluation goroutine. Start blocks until Stop
// is called.
func (s *Scheduler) Start() {
	log.Info("Scheduler started")
	go s.runDailyAlertEvaluation()
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			s.checkSchedules()
		case <-s.stop:
			return
		}
	}
}

// Stop signals the scheduler loop to exit.
func (s *Scheduler) Stop() {
	close(s.stop)
}

// checkSchedules fetches all due schedules and launches each one in a goroutine.
func (s *Scheduler) checkSchedules() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	schedules, err := s.schedRepo.ListDueSchedules(ctx)
	if err != nil {
		log.WithError(err).Error("Failed to list due schedules")
		return
	}

	for i := range schedules {
		go s.runSchedule(&schedules[i], "scheduled")
	}
}

// runSchedule executes a single scheduled scan, recording a ScanRun document
// for the attempt and updating the schedule's LastRun and NextRun timestamps.
func (s *Scheduler) runSchedule(schedule *models.ScheduledScan, triggeredBy string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	log.WithFields(log.Fields{
		"schedule":     schedule.Name,
		"triggered_by": triggeredBy,
		"org_id":       schedule.OrgID.Hex(),
	}).Info("Running scheduled scan")

	ctx := context.Background()
	run, err := s.schedRepo.CreateScanRun(ctx, &models.ScanRun{
		ScheduleID:   schedule.ID,
		OrgID:        schedule.OrgID,
		TeamID:       schedule.TeamID,
		TriggeredBy:  triggeredBy,
		TotalTargets: 0,
	})
	if err != nil {
		log.WithError(err).Error("Failed to create scan run record")
		return
	}

	targets, err := s.expandTargets(schedule)
	if err != nil {
		log.WithError(err).Error("Failed to expand targets")
		s.schedRepo.CompleteScanRun(ctx, run.ID, 0, 0, models.ScanRunStatusFailed)
		return
	}

	delay := s.modeDelay(schedule.Mode)

	if schedule.Mode == models.ScanModeStealth {
		rand.Shuffle(len(targets), func(i, j int) {
			targets[i], targets[j] = targets[j], targets[i]
		})
	}

	sem := make(chan struct{}, schedule.Concurrency)
	var wg sync.WaitGroup
	var mu sync.Mutex
	successful, failed := 0, 0

	for _, target := range targets {
		wg.Add(1)
		sem <- struct{}{}
		go func(t string) {
			defer wg.Done()
			defer func() { <-sem }()

			if delay > 0 {
				time.Sleep(delay)
			}

			err := s.scanner.ScanAndStore(ctx, t, schedule.OrgID, schedule.TeamID, nil, nil, "", "", "")
			mu.Lock()
			if err != nil {
				failed++
				log.WithError(err).WithField("target", t).Warn("Scheduled scan target failed")
			} else {
				successful++
			}
			mu.Unlock()
		}(target)
	}

	wg.Wait()

	status := models.ScanRunStatusCompleted
	if failed > 0 && successful == 0 {
		status = models.ScanRunStatusFailed
	}

	s.schedRepo.CompleteScanRun(ctx, run.ID, successful, failed, status)
	s.schedRepo.MarkScheduleRan(ctx, schedule.ID, schedule.Interval, schedule.Enabled)

	// Evaluate alerts for each successfully scanned target.
	rules, err := s.schedRepo.ListAlertRulesByOrg(ctx, schedule.OrgID)
	if err != nil {
		log.WithError(err).Error("Failed to list alert rules")
		return
	}

	for _, target := range targets {
		record, err := database.GetCertificateByHostname(ctx, s.db, s.cfg.MongoDB, s.cfg.MongoCollection, target, &models.Claims{
			IsSuperAdmin: true,
		}, nil)
		if err != nil {
			s.alerter.EvaluateScanFailed(ctx, schedule.OrgID, target, rules)
			continue
		}
		s.alerter.EvaluateCert(ctx, record, schedule.OrgID)
	}
}

// expandTargets resolves all scan targets for a schedule, filtering out
// any hostnames or IPs that match the org's exclusion list.
func (s *Scheduler) expandTargets(schedule *models.ScheduledScan) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	exclusions, err := s.exclusionRepo.List(ctx, schedule.OrgID, schedule.TeamID)
	if err != nil {
		log.WithError(err).Warn("Failed to load exclusions")
		exclusions = nil
	}

	excluded := make(map[string]bool)
	for _, e := range exclusions {
		excluded[e.Value] = true
	}

	var targets []string
	for _, t := range schedule.Targets {
		expanded, err := scanner.ExpandSubnet(t)
		if err != nil {
			log.WithError(err).WithField("target", t).Warn("Failed to expand target")
			continue
		}
		for _, host := range expanded {
			if !excluded[host] {
				targets = append(targets, host)
			}
		}
	}
	return targets, nil
}

// modeDelay returns the inter-request delay for the given scan mode.
func (s *Scheduler) modeDelay(mode models.ScanMode) time.Duration {
	switch mode {
	case models.ScanModeSlow, models.ScanModeStealth:
		return 1 * time.Second
	default:
		return 100 * time.Millisecond
	}
}

// runDailyAlertEvaluation checks all certificate records once daily and fires
// expiry alerts regardless of whether a scheduled scan has recently run.
func (s *Scheduler) runDailyAlertEvaluation() {
	for {
		s.evaluateAllCerts()
		time.Sleep(24 * time.Hour)
	}
}

// evaluateAllCerts fetches all certificate records across all organizations
// and runs expiry alert evaluation on each one. For records under NilObjectID
// (scanned by super admin with no org), EvaluateCertDirect is used instead
// to bypass org-scoped alert rule lookup.
func (s *Scheduler) evaluateAllCerts() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	log.Info("Running daily alert evaluation")

	records, err := database.GetAllCertificatesForAlerts(ctx, s.db, s.cfg.MongoDB, s.cfg.MongoCollection)
	if err != nil {
		log.WithError(err).Error("Failed to fetch certificates for alert evaluation")
		return
	}

	s.ensureDefaultAlertRules(ctx)

	for i := range records {
		record := &records[i]
		if record.OrgID == primitive.NilObjectID {
			s.alerter.EvaluateCertDirect(ctx, record)
		} else {
			s.alerter.EvaluateCert(ctx, record, record.OrgID)
		}
	}

	log.WithField("count", len(records)).Info("Daily alert evaluation complete")
}

// ensureDefaultAlertRules auto-provisions a default expiry alert rule for
// any org that has alert channels but no rules yet. Runs as part of daily
// alert evaluation so it is self-healing across restarts.
func (s *Scheduler) ensureDefaultAlertRules(ctx context.Context) {
	channels, err := s.schedRepo.GetAllAlertChannels(ctx)
	if err != nil {
		log.WithError(err).Warn("Failed to fetch alert channels for rule provisioning")
		return
	}

	seen := make(map[primitive.ObjectID]bool)
	for _, ch := range channels {
		if seen[ch.OrgID] || ch.OrgID == primitive.NilObjectID {
			continue
		}
		seen[ch.OrgID] = true
		if err := s.schedRepo.EnsureDefaultAlertRule(ctx, ch.OrgID, ch.ID); err != nil {
			log.WithError(err).WithField("org_id", ch.OrgID.Hex()).Warn("Failed to ensure default alert rule")
		}
	}
}

// TriggerNow manually triggers an immediate run of the given schedule,
// as if it were triggered by the scheduler rather than a timed tick.
func (s *Scheduler) TriggerNow(schedule *models.ScheduledScan) {
	go s.runSchedule(schedule, "manual")
}