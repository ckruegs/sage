// Package database provides MongoDB repository implementations for all
// Sage data models.
package database

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	log "github.com/sirupsen/logrus"

	"sage/internal/models"
)

const (
	schedulesCollection      = "scheduled_scans"
	scanRunsCollection       = "scan_runs"
	alertChannelsCollection  = "alert_channels"
	alertRulesCollection     = "alert_rules"
	certAlertsCollection     = "cert_alerts"
	platformConfigCollection = "platform_config"
)

// ScheduleRepository provides CRUD operations for scheduled scans,
// scan runs, alert channels, alert rules, and platform configuration.
type ScheduleRepository struct {
	client *mongo.Client
	dbName string
}

// NewScheduleRepository creates a ScheduleRepository backed by the given MongoDB client.
func NewScheduleRepository(client *mongo.Client, dbName string) *ScheduleRepository {
	return &ScheduleRepository{client: client, dbName: dbName}
}

// coll returns a handle to the named collection in the repository's database.
func (r *ScheduleRepository) coll(name string) *mongo.Collection {
	return r.client.Database(r.dbName).Collection(name)
}

// CreateSchedule inserts a new scheduled scan document and returns the created record.
func (r *ScheduleRepository) CreateSchedule(ctx context.Context, schedule *models.ScheduledScan) (*models.ScheduledScan, error) {
	schedule.ID = primitive.NewObjectID()
	now := time.Now()
	schedule.CreatedAt = now
	schedule.UpdatedAt = now
	nextRun := calculateNextRun(now, schedule.Interval)
	schedule.NextRun = &nextRun

	_, err := r.coll(schedulesCollection).InsertOne(ctx, schedule)
	if err != nil {
		return nil, err
	}
	return schedule, nil
}

// GetSchedule returns the scheduled scan with the given ID.
func (r *ScheduleRepository) GetSchedule(ctx context.Context, scheduleID primitive.ObjectID) (*models.ScheduledScan, error) {
	var schedule models.ScheduledScan
	err := r.coll(schedulesCollection).FindOne(ctx, bson.M{"_id": scheduleID}).Decode(&schedule)
	if err != nil {
		return nil, err
	}
	return &schedule, nil
}

// ListSchedules returns all scheduled scans for the given organization,
// optionally filtered by team.
func (r *ScheduleRepository) ListSchedules(ctx context.Context, orgID primitive.ObjectID, teamID *primitive.ObjectID) ([]models.ScheduledScan, error) {
	filter := bson.M{"org_id": orgID}
	if teamID != nil {
		filter["team_id"] = teamID
	}

	cursor, err := r.coll(schedulesCollection).Find(
		ctx,
		filter,
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}),
	)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var schedules []models.ScheduledScan
	if err := cursor.All(ctx, &schedules); err != nil {
		return nil, err
	}
	return schedules, nil
}

// ListDueSchedules returns all enabled scheduled scans whose NextRun time
// is at or before now, across all organizations.
func (r *ScheduleRepository) ListDueSchedules(ctx context.Context) ([]models.ScheduledScan, error) {
	now := time.Now()
	cursor, err := r.coll(schedulesCollection).Find(ctx, bson.M{
		"enabled":  true,
		"next_run": bson.M{"$lte": now},
	})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var schedules []models.ScheduledScan
	if err := cursor.All(ctx, &schedules); err != nil {
		return nil, err
	}
	return schedules, nil
}

// UpdateSchedule replaces the scheduled scan document with the given ID.
func (r *ScheduleRepository) UpdateSchedule(ctx context.Context, schedule *models.ScheduledScan) error {
	schedule.UpdatedAt = time.Now()
	_, err := r.coll(schedulesCollection).ReplaceOne(
		ctx,
		bson.M{"_id": schedule.ID},
		schedule,
	)
	return err
}

// MarkScheduleRan updates LastRun to now and sets NextRun based on the
// schedule's configured interval. If enabled is false, NextRun is not updated.
func (r *ScheduleRepository) MarkScheduleRan(ctx context.Context, scheduleID primitive.ObjectID, interval models.ScanInterval, enabled bool) error {
	now := time.Now()
	update := bson.M{
		"last_run":   now,
		"updated_at": now,
	}
	if enabled {
		nextRun := calculateNextRun(now, interval)
		update["next_run"] = nextRun
	}
	_, err := r.coll(schedulesCollection).UpdateOne(
		ctx,
		bson.M{"_id": scheduleID},
		bson.M{"$set": update},
	)
	return err
}

// DeleteSchedule removes the scheduled scan with the given ID.
func (r *ScheduleRepository) DeleteSchedule(ctx context.Context, scheduleID primitive.ObjectID) error {
	_, err := r.coll(schedulesCollection).DeleteOne(ctx, bson.M{"_id": scheduleID})
	return err
}

// ToggleSchedule enables or disables a scheduled scan and updates NextRun
// when enabling so it runs at the correct future time.
func (r *ScheduleRepository) ToggleSchedule(ctx context.Context, scheduleID primitive.ObjectID, enabled bool) error {
	update := bson.M{
		"enabled":    enabled,
		"updated_at": time.Now(),
	}
	if enabled {
		schedule, err := r.GetSchedule(ctx, scheduleID)
		if err != nil {
			return err
		}
		nextRun := calculateNextRun(time.Now(), schedule.Interval)
		update["next_run"] = nextRun
	}
	_, err := r.coll(schedulesCollection).UpdateOne(
		ctx,
		bson.M{"_id": scheduleID},
		bson.M{"$set": update},
	)
	return err
}

// calculateNextRun returns the next run time for a schedule based on its interval.
func calculateNextRun(from time.Time, interval models.ScanInterval) time.Time {
	durations := map[models.ScanInterval]time.Duration{
		models.ScanInterval1h:   1 * time.Hour,
		models.ScanInterval6h:   6 * time.Hour,
		models.ScanInterval12h:  12 * time.Hour,
		models.ScanInterval24h:  24 * time.Hour,
		models.ScanInterval168h: 168 * time.Hour,
		models.ScanInterval720h: 720 * time.Hour,
	}
	if d, ok := durations[interval]; ok {
		return from.Add(d)
	}
	return from.Add(24 * time.Hour)
}

// CreateScanRun inserts a new scan run record and returns it.
func (r *ScheduleRepository) CreateScanRun(ctx context.Context, run *models.ScanRun) (*models.ScanRun, error) {
	run.ID = primitive.NewObjectID()
	run.StartedAt = time.Now()
	run.CreatedAt = time.Now()
	run.Status = models.ScanRunStatusRunning

	_, err := r.coll(scanRunsCollection).InsertOne(ctx, run)
	if err != nil {
		return nil, err
	}
	return run, nil
}

// CompleteScanRun marks a scan run as finished with the given status and counts.
func (r *ScheduleRepository) CompleteScanRun(ctx context.Context, runID primitive.ObjectID, successful, failed int, status models.ScanRunStatus) error {
	now := time.Now()
	_, err := r.coll(scanRunsCollection).UpdateOne(
		ctx,
		bson.M{"_id": runID},
		bson.M{"$set": bson.M{
			"status":       status,
			"successful":   successful,
			"failed":       failed,
			"completed_at": now,
		}},
	)
	return err
}

// ListScanRuns returns the most recent scan runs for the given schedule,
// up to the specified limit.
func (r *ScheduleRepository) ListScanRuns(ctx context.Context, scheduleID primitive.ObjectID, limit int64) ([]models.ScanRun, error) {
	cursor, err := r.coll(scanRunsCollection).Find(
		ctx,
		bson.M{"schedule_id": scheduleID},
		options.Find().
			SetSort(bson.D{{Key: "started_at", Value: -1}}).
			SetLimit(limit),
	)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var runs []models.ScanRun
	if err := cursor.All(ctx, &runs); err != nil {
		return nil, err
	}
	return runs, nil
}

// CreateAlertChannel inserts a new alert channel document and returns it.
func (r *ScheduleRepository) CreateAlertChannel(ctx context.Context, channel *models.AlertChannel) (*models.AlertChannel, error) {
	channel.ID = primitive.NewObjectID()
	now := time.Now()
	channel.CreatedAt = now
	channel.UpdatedAt = now

	_, err := r.coll(alertChannelsCollection).InsertOne(ctx, channel)
	if err != nil {
		return nil, err
	}
	return channel, nil
}

// GetAlertChannel returns the alert channel with the given ID.
func (r *ScheduleRepository) GetAlertChannel(ctx context.Context, channelID primitive.ObjectID) (*models.AlertChannel, error) {
	var channel models.AlertChannel
	err := r.coll(alertChannelsCollection).FindOne(ctx, bson.M{"_id": channelID}).Decode(&channel)
	if err != nil {
		return nil, err
	}
	return &channel, nil
}

// ListAlertChannels returns all alert channels for the given organization.
func (r *ScheduleRepository) ListAlertChannels(ctx context.Context, orgID primitive.ObjectID) ([]models.AlertChannel, error) {
	cursor, err := r.coll(alertChannelsCollection).Find(ctx, bson.M{"org_id": orgID})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var channels []models.AlertChannel
	if err := cursor.All(ctx, &channels); err != nil {
		return nil, err
	}
	return channels, nil
}

// DeleteAlertChannel removes the alert channel with the given ID.
func (r *ScheduleRepository) DeleteAlertChannel(ctx context.Context, channelID primitive.ObjectID) error {
	_, err := r.coll(alertChannelsCollection).DeleteOne(ctx, bson.M{"_id": channelID})
	return err
}

// GetAllAlertChannels returns all enabled alert channels across all organizations,
// used for auto-provisioning default alert rules on startup.
func (r *ScheduleRepository) GetAllAlertChannels(ctx context.Context) ([]models.AlertChannel, error) {
	cursor, err := r.coll(alertChannelsCollection).Find(ctx, bson.M{"enabled": true})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var channels []models.AlertChannel
	if err := cursor.All(ctx, &channels); err != nil {
		return nil, err
	}
	return channels, nil
}

// CreateAlertRule inserts a new alert rule document and returns it.
func (r *ScheduleRepository) CreateAlertRule(ctx context.Context, rule *models.AlertRule) (*models.AlertRule, error) {
	rule.ID = primitive.NewObjectID()
	now := time.Now()
	rule.CreatedAt = now
	rule.UpdatedAt = now

	_, err := r.coll(alertRulesCollection).InsertOne(ctx, rule)
	if err != nil {
		return nil, err
	}
	return rule, nil
}

// ListAlertRulesByOrg returns all enabled alert rules for the given organization.
func (r *ScheduleRepository) ListAlertRulesByOrg(ctx context.Context, orgID primitive.ObjectID) ([]models.AlertRule, error) {
	cursor, err := r.coll(alertRulesCollection).Find(ctx, bson.M{
		"org_id":  orgID,
		"enabled": true,
	})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var rules []models.AlertRule
	if err := cursor.All(ctx, &rules); err != nil {
		return nil, err
	}
	return rules, nil
}

// EnsureDefaultAlertRule creates a default expiry alert rule for the given org
// linked to channelID if no rules exist yet for that org. Called automatically
// when a new alert channel is created.
func (r *ScheduleRepository) EnsureDefaultAlertRule(ctx context.Context, orgID, channelID primitive.ObjectID) error {
	count, err := r.coll(alertRulesCollection).CountDocuments(ctx, bson.M{"org_id": orgID})
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	now := time.Now()
	_, err = r.coll(alertRulesCollection).InsertOne(ctx, bson.M{
		"org_id":      orgID,
		"channel_id":  channelID,
		"trigger":     string(models.AlertTriggerExpiry),
		"days_before": []int{90, 30, 14, 7, 1},
		"enabled":     true,
		"created_at":  now,
		"updated_at":  now,
	})
	return err
}

// HasAlertFired reports whether an alert has already been sent for the given
// hostname and threshold within the given organization and has not been resolved.
func (r *ScheduleRepository) HasAlertFired(ctx context.Context, orgID primitive.ObjectID, hostname string, threshold int) (bool, error) {
	count, err := r.coll(certAlertsCollection).CountDocuments(ctx, bson.M{
		"org_id":         orgID,
		"hostname":       hostname,
		"threshold_days": threshold,
		"resolved_at":    bson.M{"$exists": false},
	})
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// RecordAlert inserts a cert alert document marking that an alert was sent
// for the given hostname and threshold.
func (r *ScheduleRepository) RecordAlert(ctx context.Context, alert *models.CertAlert) {
	alert.ID = primitive.NewObjectID()
	alert.AlertedAt = time.Now()
	alert.CreatedAt = time.Now()

	if _, err := r.coll(certAlertsCollection).InsertOne(ctx, alert); err != nil {
		log.WithError(err).Error("Failed to record cert alert")
	}
}

// ResolveAlerts marks all unresolved alerts for the given hostname as resolved.
// Called when a certificate is renewed (more than 90 days remaining).
func (r *ScheduleRepository) ResolveAlerts(ctx context.Context, orgID primitive.ObjectID, hostname string) {
	now := time.Now()
	if _, err := r.coll(certAlertsCollection).UpdateMany(
		ctx,
		bson.M{
			"org_id":      orgID,
			"hostname":    hostname,
			"resolved_at": bson.M{"$exists": false},
		},
		bson.M{"$set": bson.M{"resolved_at": now}},
	); err != nil {
		log.WithError(err).Error("Failed to resolve cert alerts")
	}
}

// GetPlatformConfig returns the platform-wide configuration document,
// which contains the fallback SMTP settings used for alert delivery.
// Returns nil without error if no config has been set yet.
func (r *ScheduleRepository) GetPlatformConfig(ctx context.Context) (*models.PlatformConfig, error) {
	var cfg models.PlatformConfig
	err := r.coll(platformConfigCollection).FindOne(ctx, bson.M{}).Decode(&cfg)
	if err != nil {
		if err == mongo.ErrNoDocuments {
			return nil, nil
		}
		return nil, err
	}
	return &cfg, nil
}

// UpsertPlatformConfig replaces the platform configuration document,
// creating it if it does not exist.
func (r *ScheduleRepository) UpsertPlatformConfig(ctx context.Context, cfg *models.PlatformConfig) error {
	opts := options.Replace().SetUpsert(true)
	_, err := r.coll(platformConfigCollection).ReplaceOne(
		ctx,
		bson.M{},
		cfg,
		opts,
	)
	return err
}