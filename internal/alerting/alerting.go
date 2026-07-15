// Package alerting evaluates certificate scan results against org-defined
// alert rules and dispatches notifications via email or webhook when
// thresholds are crossed or scans fail.
package alerting

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/smtp"
	"strings"
	"time"

	log "github.com/sirupsen/logrus"
	"go.mongodb.org/mongo-driver/bson/primitive"

	"sage/internal/auth"
	"sage/internal/config"
	"sage/internal/database"
	"sage/internal/models"
)

// Alerter handles certificate expiry alert evaluation and notification dispatch.
type Alerter struct {
	schedRepo *database.ScheduleRepository
	authRepo  *auth.Repository
	cfg       *config.Config
}

// New creates an Alerter backed by the given schedule repository, auth
// repository, and platform configuration.
func New(schedRepo *database.ScheduleRepository, authRepo *auth.Repository, cfg *config.Config) *Alerter {
	return &Alerter{schedRepo: schedRepo, authRepo: authRepo, cfg: cfg}
}

// EvaluateCert checks the most recent certificate on record against the org's
// expiry-based alert rules and sends notifications for any threshold that has
// been crossed but not yet alerted on. If the certificate has more than 90
// days of validity remaining (e.g. after renewal), any previously fired alerts
// for the hostname are resolved and no further checks run.
func (a *Alerter) EvaluateCert(ctx context.Context, record *models.CertificateRecord, orgID primitive.ObjectID) {
	if len(record.Certificates) == 0 {
		return
	}

	cert := record.Certificates[0]
	daysUntilExpiry := int(time.Until(time.Unix(cert.NotAfter, 0)).Hours() / 24)

	// Cert was recently renewed — resolve existing alerts and stop.
	if daysUntilExpiry > 90 {
		a.schedRepo.ResolveAlerts(ctx, orgID, record.Hostname)
		return
	}

	rules, err := a.schedRepo.ListAlertRulesByOrg(ctx, orgID)
	if err != nil {
		log.WithError(err).Error("Failed to list alert rules")
		return
	}

	for _, rule := range rules {
		if rule.Trigger != models.AlertTriggerExpiry {
			continue
		}

		for _, threshold := range rule.DaysBefore {
			if daysUntilExpiry > threshold {
				continue
			}

			fired, err := a.schedRepo.HasAlertFired(ctx, orgID, record.Hostname, threshold)
			if err != nil || fired {
				continue
			}

			channel, err := a.schedRepo.GetAlertChannel(ctx, rule.ChannelID)
			if err != nil || !channel.Enabled {
				continue
			}

			smtpCfg, err := a.resolveSmtp(ctx, channel)
			if err != nil {
				log.WithError(err).Warn("Failed to resolve SMTP config")
				continue
			}

			var sendErr error
			switch channel.Type {
			case models.AlertChannelEmail:
				sendErr = a.sendEmail(smtpCfg, channel, record, daysUntilExpiry, threshold)
			case models.AlertChannelWebhook:
				sendErr = a.sendWebhook(channel, record.Hostname, daysUntilExpiry, threshold)
			}

			if sendErr != nil {
				log.WithError(sendErr).WithFields(log.Fields{
					"hostname":  record.Hostname,
					"threshold": threshold,
					"channel":   channel.Name,
				}).Error("Failed to send alert")
				continue
			}

			a.schedRepo.RecordAlert(ctx, &models.CertAlert{
				OrgID:         orgID,
				TeamID:        record.TeamID,
				Hostname:      record.Hostname,
				ThresholdDays: threshold,
			})

			log.WithFields(log.Fields{
				"hostname":  record.Hostname,
				"threshold": threshold,
				"channel":   channel.Name,
			}).Info("Alert sent")
		}
	}
}

// EvaluateCertDirect evaluates a certificate record that has no org (e.g.
// scanned by super admin) and fires alerts directly to the platform default
// email and cert owner if set, bypassing org-scoped alert rules.
func (a *Alerter) EvaluateCertDirect(ctx context.Context, record *models.CertificateRecord) {
	if len(record.Certificates) == 0 {
		return
	}

	cert := record.Certificates[0]
	daysUntilExpiry := int(time.Until(time.Unix(cert.NotAfter, 0)).Hours() / 24)

	if daysUntilExpiry > 90 {
		return
	}

	thresholds := []int{90, 30, 14, 7, 1}
	for _, threshold := range thresholds {
		if daysUntilExpiry > threshold {
			continue
		}

		fired, err := a.schedRepo.HasAlertFired(ctx, primitive.NilObjectID, record.Hostname, threshold)
		if err != nil || fired {
			continue
		}

		recipients := a.assembleRecipientsDirect(ctx, record)
		if len(recipients) == 0 {
			log.WithField("hostname", record.Hostname).Warn("No recipients for direct alert")
			continue
		}

		platformCfg, err := a.schedRepo.GetPlatformConfig(ctx)
		if err != nil || platformCfg == nil || platformCfg.SMTPConfig.Host == "" {
			log.Warn("No platform SMTP config for direct alert")
			return
		}
		smtpCfg := &platformCfg.SMTPConfig

		subject := fmt.Sprintf("[Sage] Certificate expiring in %d days: %s", daysUntilExpiry, record.Hostname)
		body := fmt.Sprintf(`Certificate Expiry Alert

Host:         %s
Days Left:    %d
Threshold:    %d days
Last Scanned: %s
Alert Sent:   %s

Please renew this certificate before it expires.

-- Sage Certificate Monitor`,
			record.Hostname,
			daysUntilExpiry,
			threshold,
			record.ScanTime.Format("2006-01-02 15:04:05"),
			time.Now().Format("2006-01-02 15:04:05"))

		var sendErr error
		for _, to := range recipients {
			if err := a.sendSMTP(smtpCfg, to, subject, body); err != nil {
				sendErr = err
				log.WithError(err).WithField("to", to).Warn("Failed to send direct alert email")
			}
		}

		if sendErr == nil {
			a.schedRepo.RecordAlert(ctx, &models.CertAlert{
				OrgID:         primitive.NilObjectID,
				Hostname:      record.Hostname,
				ThresholdDays: threshold,
			})
			log.WithFields(log.Fields{
				"hostname":  record.Hostname,
				"threshold": threshold,
			}).Info("Direct alert sent")
		}
	}
}

// EvaluateScanFailed sends notifications via every channel attached to a
// scan-failure alert rule for the given org. Channels that are disabled or
// have no resolvable SMTP config are skipped silently.
func (a *Alerter) EvaluateScanFailed(ctx context.Context, orgID primitive.ObjectID, hostname string, rules []models.AlertRule) {
	// Construct a minimal record for email merging — owner fields will be
	// empty for failed scans since nothing was stored.
	record := &models.CertificateRecord{Hostname: hostname}

	for _, rule := range rules {
		if rule.Trigger != models.AlertTriggerScanFailed {
			continue
		}

		channel, err := a.schedRepo.GetAlertChannel(ctx, rule.ChannelID)
		if err != nil || !channel.Enabled {
			continue
		}

		smtpCfg, err := a.resolveSmtp(ctx, channel)
		if err != nil {
			continue
		}

		switch channel.Type {
		case models.AlertChannelEmail:
			a.sendScanFailedEmail(smtpCfg, channel, record)
		case models.AlertChannelWebhook:
			a.sendScanFailedWebhook(channel, hostname)
		}
	}
}

// resolveSmtp returns the SMTP configuration to use for a channel, preferring
// the channel's own config and falling back to the platform-wide config.
// Returns an error if neither has a usable host set.
func (a *Alerter) resolveSmtp(ctx context.Context, channel *models.AlertChannel) (*models.SMTPConfig, error) {
	if channel.SMTPConfig != nil && channel.SMTPConfig.Host != "" {
		log.WithFields(log.Fields{
			"host": channel.SMTPConfig.Host,
			"port": channel.SMTPConfig.Port,
			"tls":  channel.SMTPConfig.TLS,
		}).Debug("Resolved platform SMTP config")
		return channel.SMTPConfig, nil
	}

	platformCfg, err := a.schedRepo.GetPlatformConfig(ctx)
	if err != nil {
		return nil, err
	}
	if platformCfg == nil || platformCfg.SMTPConfig.Host == "" {
		return nil, fmt.Errorf("no SMTP config available")
	}
	log.WithFields(log.Fields{
		"host": platformCfg.SMTPConfig.Host,
		"port": platformCfg.SMTPConfig.Port,
		"tls":  platformCfg.SMTPConfig.TLS,
	}).Debug("Resolved platform SMTP config")
	return &platformCfg.SMTPConfig, nil
}

// assembleRecipients builds the deduplicated list of email recipients for a
// cert alert: channel recipients + cert owner email + team member emails +
// org admin emails + platform default email.
func (a *Alerter) assembleRecipients(ctx context.Context, channel *models.AlertChannel, record *models.CertificateRecord) []string {
	seen := make(map[string]bool)
	var recipients []string

	add := func(email string) {
		email = strings.TrimSpace(email)
		if email == "" || seen[email] {
			return
		}
		seen[email] = true
		recipients = append(recipients, email)
	}

	// 1. Channel recipients
	for _, r := range channel.Recipients {
		add(r)
	}

	// 2. Individual owner email (contact person)
	add(record.OwnerEmail)

	// 3. Team member emails if team-owned
	if record.OwnerTeamID != nil {
		emails, err := a.authRepo.GetTeamMemberEmails(ctx, *record.OwnerTeamID)
		if err != nil {
			log.WithError(err).Warn("Failed to fetch team member emails for alert")
		} else {
			for _, email := range emails {
				add(email)
			}
		}
	}

	// 4. Org admin emails
	if record.OrgID != (primitive.ObjectID{}) {
		emails, err := a.authRepo.GetOrgAdminEmails(ctx, record.OrgID)
		if err != nil {
			log.WithError(err).Warn("Failed to fetch org admin emails for alert")
		} else {
			for _, email := range emails {
				add(email)
			}
		}
	}

	// 5. Platform default email (super admin inbox, always included)
	if a.cfg != nil {
		add(a.cfg.AlertDefaultEmail)
	}

	return recipients
}

// assembleRecipientsDirect builds recipients for certs with no org or channel.
// Includes the cert owner email and the platform default email only.
func (a *Alerter) assembleRecipientsDirect(ctx context.Context, record *models.CertificateRecord) []string {
	seen := make(map[string]bool)
	var recipients []string

	add := func(email string) {
		email = strings.TrimSpace(email)
		if email == "" || seen[email] {
			return
		}
		seen[email] = true
		recipients = append(recipients, email)
	}

	add(record.OwnerEmail)
	if a.cfg != nil {
		add(a.cfg.AlertDefaultEmail)
	}

	return recipients
}

// sendEmail sends a certificate-expiry notification to all assembled recipients.
func (a *Alerter) sendEmail(cfg *models.SMTPConfig, channel *models.AlertChannel, record *models.CertificateRecord, daysLeft, threshold int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	recipients := a.assembleRecipients(ctx, channel, record)
	if len(recipients) == 0 {
		return fmt.Errorf("no recipients configured")
	}

	subject := fmt.Sprintf("[Sage] Certificate expiring in %d days: %s", daysLeft, record.Hostname)
	body := fmt.Sprintf(`Certificate Expiry Alert

Host:         %s
Days Left:    %d
Threshold:    %d days
Last Scanned: %s
Alert Sent:   %s

Please renew this certificate before it expires.

-- Sage Certificate Monitor`,
		record.Hostname,
		daysLeft,
		threshold,
		record.ScanTime.Format("2006-01-02 15:04:05"),
		time.Now().Format("2006-01-02 15:04:05"))

	var lastErr error
	for _, to := range recipients {
		if err := a.sendSMTP(cfg, to, subject, body); err != nil {
			lastErr = err
			log.WithError(err).WithField("to", to).Warn("Failed to send email to recipient")
		}
	}
	return lastErr
}

// sendScanFailedEmail sends a scan-failure notification to all assembled recipients.
func (a *Alerter) sendScanFailedEmail(cfg *models.SMTPConfig, channel *models.AlertChannel, record *models.CertificateRecord) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	recipients := a.assembleRecipients(ctx, channel, record)
	if len(recipients) == 0 {
		return fmt.Errorf("no recipients configured")
	}

	subject := fmt.Sprintf("[Sage] Scan failed: %s", record.Hostname)
	body := fmt.Sprintf(`Scan Failed Alert

Host:       %s
Alert Sent: %s

Sage was unable to scan this host. Please check connectivity.

-- Sage Certificate Monitor`,
		record.Hostname,
		time.Now().Format("2006-01-02 15:04:05"))

	var lastErr error
	for _, to := range recipients {
		if err := a.sendSMTP(cfg, to, subject, body); err != nil {
			lastErr = err
			log.WithError(err).WithField("to", to).Warn("Failed to send scan-failed email to recipient")
		}
	}
	return lastErr
}

// sendSMTP connects to cfg.Host:cfg.Port and delivers msg to the given
// recipient. Handles both STARTTLS (via smtp.Dial) and raw TLS (via tls.Dial)
// depending on cfg.TLS. For local connections (127.0.0.1, localhost),
// certificate verification is skipped to support Proton Mail Bridge.
func (a *Alerter) sendSMTP(cfg *models.SMTPConfig, to, subject, body string) error {
	addr := fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)

	msg := []byte(fmt.Sprintf("From: %s <%s>\r\nTo: %s\r\nSubject: %s\r\n\r\n%s",
		cfg.FromName, cfg.FromAddress, to, subject, body))

	var smtpAuth smtp.Auth
	if cfg.Username != "" {
		smtpAuth = smtp.PlainAuth("", cfg.Username, cfg.Password, cfg.Host)
	}

	if cfg.TLS {
		tlsCfg := &tls.Config{
			ServerName:         cfg.Host,
			InsecureSkipVerify: cfg.Host == "127.0.0.1" || cfg.Host == "localhost",
		}
		conn, err := tls.Dial("tcp", addr, tlsCfg)
		if err != nil {
			return err
		}
		client, err := smtp.NewClient(conn, cfg.Host)
		if err != nil {
			return err
		}
		defer client.Close()
		if smtpAuth != nil {
			if err := client.Auth(smtpAuth); err != nil {
				return err
			}
		}
		if err := client.Mail(cfg.FromAddress); err != nil {
			return err
		}
		if err := client.Rcpt(to); err != nil {
			return err
		}
		w, err := client.Data()
		if err != nil {
			return err
		}
		_, err = w.Write(msg)
		return err
	}

	// STARTTLS path — used for Proton Mail Bridge and standard SMTP relays.
	c, err := smtp.Dial(addr)
	if err != nil {
		return err
	}
	defer c.Close()

	if ok, _ := c.Extension("STARTTLS"); ok {
		tlsCfg := &tls.Config{
			ServerName:         cfg.Host,
			InsecureSkipVerify: cfg.Host == "127.0.0.1" || cfg.Host == "localhost",
		}
		if err := c.StartTLS(tlsCfg); err != nil {
			return err
		}
	}

	if smtpAuth != nil {
		if err := c.Auth(smtpAuth); err != nil {
			return err
		}
	}
	if err := c.Mail(cfg.FromAddress); err != nil {
		return err
	}
	if err := c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	return w.Close()
}

// webhookPayload is the JSON body posted to a webhook alert channel.
type webhookPayload struct {
	Event     string `json:"event"`
	Hostname  string `json:"hostname"`
	DaysLeft  int    `json:"days_left,omitempty"`
	Threshold int    `json:"threshold,omitempty"`
	Timestamp string `json:"timestamp"`
}

// sendWebhook posts a cert_expiry event for hostname to the channel's
// configured webhook URL.
func (a *Alerter) sendWebhook(channel *models.AlertChannel, hostname string, daysLeft, threshold int) error {
	if channel.WebhookConfig == nil || channel.WebhookConfig.URL == "" {
		return fmt.Errorf("no webhook URL configured")
	}

	payload := webhookPayload{
		Event:     "cert_expiry",
		Hostname:  hostname,
		DaysLeft:  daysLeft,
		Threshold: threshold,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}

	return a.postWebhook(channel.WebhookConfig, payload)
}

// sendScanFailedWebhook posts a scan_failed event for hostname to the
// channel's configured webhook URL. Errors are logged but not returned
// since scan-failure notifications are best-effort.
func (a *Alerter) sendScanFailedWebhook(channel *models.AlertChannel, hostname string) {
	if channel.WebhookConfig == nil {
		return
	}

	payload := webhookPayload{
		Event:     "scan_failed",
		Hostname:  hostname,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}

	if err := a.postWebhook(channel.WebhookConfig, payload); err != nil {
		log.WithError(err).Error("Failed to send scan failed webhook")
	}
}

// postWebhook JSON-encodes payload and POSTs it to cfg.URL, attaching any
// custom headers and an HMAC-SHA256 signature in X-Sage-Signature if a
// secret is configured.
func (a *Alerter) postWebhook(cfg *models.WebhookConfig, payload interface{}) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequest("POST", cfg.URL, bytes.NewBuffer(data))
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Sage-Monitor/1.0")

	for k, v := range cfg.Headers {
		req.Header.Set(k, v)
	}

	if cfg.Secret != "" {
		mac := hmac.New(sha256.New, []byte(cfg.Secret))
		mac.Write(data)
		sig := hex.EncodeToString(mac.Sum(nil))
		req.Header.Set("X-Sage-Signature", "sha256="+sig)
	}

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return fmt.Errorf("webhook returned status %d", resp.StatusCode)
	}

	return nil
}