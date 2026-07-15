// Package models defines the core data types shared across all Sage packages.
// These types are persisted in MongoDB and serialized to JSON for the REST API.
package models

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Organization represents a tenant in the Sage multi-tenant model.
// Each organization has its own isolated certificate inventory, teams, and users.
type Organization struct {
	ID        primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	Name      string             `bson:"name" json:"name"`
	Domain    string             `bson:"domain" json:"domain"`
	CreatedAt time.Time          `bson:"created_at" json:"created_at"`
	UpdatedAt time.Time          `bson:"updated_at" json:"updated_at"`
}

// Team represents a group of users within an organization.
// Certificates are owned by teams rather than individuals, allowing any
// team member to manage certs owned by their team.
type Team struct {
	ID          primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	OrgID       primitive.ObjectID `bson:"org_id" json:"org_id"`
	Name        string             `bson:"name" json:"name"`
	Description string             `bson:"description" json:"description"`
	CreatedAt   time.Time          `bson:"created_at" json:"created_at"`
	UpdatedAt   time.Time          `bson:"updated_at" json:"updated_at"`
}

// User represents an authenticated user within an organization.
// PasswordHash is never serialized to JSON.
type User struct {
	ID           primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	OrgID        primitive.ObjectID `bson:"org_id" json:"org_id"`
	Username     string             `bson:"username" json:"username"`
	Email        string             `bson:"email" json:"email"`
	PasswordHash string             `bson:"password_hash" json:"-"`
	IsSuperAdmin bool               `bson:"is_super_admin" json:"is_super_admin"`
	IsActive     bool               `bson:"is_active" json:"is_active"`
	CreatedAt    time.Time          `bson:"created_at" json:"created_at"`
	UpdatedAt    time.Time          `bson:"updated_at" json:"updated_at"`
}

// Role defines the permission level of a user within a team or organization.
type Role string

const (
	// RoleSuperAdmin has unrestricted access across all organizations.
	RoleSuperAdmin Role = "super_admin"
	// RoleOrgAdmin can manage users, teams, schedules, and all certs within their org.
	RoleOrgAdmin Role = "org_admin"
	// RoleTeamAdmin can manage team members and certs owned by their team.
	RoleTeamAdmin Role = "team_admin"
	// RoleTeamUser can scan hosts and manage certs owned by their team.
	RoleTeamUser Role = "team_user"
)

// UserTeamMembership links a user to a team within an organization with a specific role.
// TeamID may be nil for org-level memberships (no specific team assignment).
type UserTeamMembership struct {
	ID        primitive.ObjectID  `bson:"_id,omitempty" json:"id"`
	UserID    primitive.ObjectID  `bson:"user_id" json:"user_id"`
	TeamID    *primitive.ObjectID `bson:"team_id,omitempty" json:"team_id,omitempty"`
	OrgID     primitive.ObjectID  `bson:"org_id" json:"org_id"`
	Role      Role                `bson:"role" json:"role"`
	CreatedAt time.Time           `bson:"created_at" json:"created_at"`
	UpdatedAt time.Time           `bson:"updated_at" json:"updated_at"`
}

// ScanMetadata tracks aggregate statistics about a certificate record's scan history.
type ScanMetadata struct {
	ScanCount     int       `bson:"scan_count" json:"scan_count"`
	FirstScanTime time.Time `bson:"first_scan_time" json:"first_scan_time"`
	CertChanged   bool      `bson:"cert_changed" json:"cert_changed"`
}

// Certificate represents a single X.509 certificate in a chain returned by a TLS scan.
type Certificate struct {
	Subject            string   `bson:"subject" json:"subject"`
	Issuer             string   `bson:"issuer" json:"issuer"`
	NotBefore          int64    `bson:"not_before" json:"not_before"`
	NotAfter           int64    `bson:"not_after" json:"not_after"`
	SerialNumber       string   `bson:"serial_number" json:"serial_number"`
	SignatureAlgorithm string   `bson:"signature_algorithm" json:"signature_algorithm"`
	IsCA               bool     `bson:"is_ca" json:"is_ca"`
	DNSNames           []string `bson:"dns_names" json:"dns_names"`
}

// CertificateRecord is the primary document stored in MongoDB for each scanned host.
// One document exists per unique hostname + org + team combination.
// IPs are accumulated across scans using $addToSet to prevent duplication.
//
// Ownership fields:
//   - OwnerTeamID is the primary ownership indicator — any member of this team can manage the cert.
//   - OwnerID and OwnerUsername/OwnerEmail identify the contact person for audit and alert purposes.
//   - OwnerTeamName is denormalized for display without requiring a team lookup.
type CertificateRecord struct {
	ID            primitive.ObjectID  `bson:"_id,omitempty" json:"id"`
	Hostname      string              `bson:"hostname" json:"hostname"`
	OrgID         primitive.ObjectID  `bson:"org_id" json:"org_id"`
	TeamID        *primitive.ObjectID `bson:"team_id,omitempty" json:"team_id,omitempty"`
	OwnerID       *primitive.ObjectID `bson:"owner_id,omitempty" json:"owner_id,omitempty"`
	OwnerTeamID   *primitive.ObjectID `bson:"owner_team_id,omitempty" json:"owner_team_id,omitempty"`
	OwnerUsername string              `bson:"owner_username,omitempty" json:"owner_username,omitempty"`
	OwnerEmail    string              `bson:"owner_email,omitempty" json:"owner_email,omitempty"`
	OwnerTeamName string              `bson:"owner_team_name,omitempty" json:"owner_team_name,omitempty"`
	IPs           []string            `bson:"ips" json:"ips"`
	ScanTime      time.Time           `bson:"scan_time" json:"scan_time"`
	Certificates  []Certificate       `bson:"certificates" json:"certificates"`
	Metadata      ScanMetadata        `bson:"metadata" json:"metadata"`
	CreatedAt     time.Time           `bson:"created_at" json:"created_at"`
	UpdatedAt     time.Time           `bson:"updated_at" json:"updated_at"`
}

// Claims carries the identity and authorization context extracted from a JWT.
// It is stored in the Gin context by the auth middleware and retrieved by handlers.
type Claims struct {
	TokenID      string    `json:"token_id"`
	UserID       string    `json:"user_id"`
	Username     string    `json:"username"`
	Email        string    `json:"email"`
	OrgID        string    `json:"org_id"`
	IsSuperAdmin bool      `json:"is_super_admin"`
	Roles        []string  `json:"roles"`
	ExpiresAt    time.Time `json:"expires_at"`
}

// IsGuest reports whether this token belongs to an unauthenticated guest user.
// Guest tokens are auto-issued on first page load and grant read-only access.
func (c *Claims) IsGuest() bool {
	for _, r := range c.Roles {
		if r == "guest" {
			return true
		}
	}
	return false
}

// LoginRequest is the JSON payload for POST /auth/login.
type LoginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// LoginResponse is returned on successful authentication.
type LoginResponse struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
	User      UserInfo  `json:"user"`
}

// UserInfo is a safe, non-sensitive subset of User fields returned in API responses.
// It omits the password hash and other internal fields.
type UserInfo struct {
	ID           string   `json:"id"`
	Username     string   `json:"username"`
	Email        string   `json:"email"`
	OrgID        string   `json:"org_id"`
	IsSuperAdmin bool     `json:"is_super_admin"`
	Roles        []string `json:"roles"`
}

// ScanMode controls the rate and ordering of requests during a scan.
type ScanMode string

const (
	// ScanModeNormal runs at 10 requests/sec sequentially.
	ScanModeNormal ScanMode = "normal"
	// ScanModeSlow runs at 1 request/sec sequentially, suitable for sensitive targets.
	ScanModeSlow ScanMode = "slow"
	// ScanModeStealth runs at 1 request/sec with randomized ordering.
	ScanModeStealth ScanMode = "stealth"
)

// ScanInterval defines how frequently a scheduled scan repeats.
type ScanInterval string

const (
	ScanInterval1h   ScanInterval = "1h"
	ScanInterval6h   ScanInterval = "6h"
	ScanInterval12h  ScanInterval = "12h"
	ScanInterval24h  ScanInterval = "24h"
	ScanInterval168h ScanInterval = "168h" // weekly
	ScanInterval720h ScanInterval = "720h" // approximately monthly
)

// ScheduleWindow restricts when a scheduled scan may run.
// If Enabled is false the scan runs at any time.
type ScheduleWindow struct {
	Enabled   bool     `bson:"enabled" json:"enabled"`
	Timezone  string   `bson:"timezone" json:"timezone"`
	Days      []string `bson:"days" json:"days"`
	StartTime string   `bson:"start_time" json:"start_time"`
	EndTime   string   `bson:"end_time" json:"end_time"`
}

// ScheduledScan defines an automated recurring scan job for an org or team.
type ScheduledScan struct {
	ID          primitive.ObjectID  `bson:"_id,omitempty" json:"id"`
	OrgID       primitive.ObjectID  `bson:"org_id" json:"org_id"`
	TeamID      *primitive.ObjectID `bson:"team_id,omitempty" json:"team_id,omitempty"`
	Name        string              `bson:"name" json:"name"`
	Targets     []string            `bson:"targets" json:"targets"`
	Exclusions  []string            `bson:"exclusions" json:"exclusions"`
	Ports       []int               `bson:"ports" json:"ports"`
	Interval    ScanInterval        `bson:"interval" json:"interval"`
	Mode        ScanMode            `bson:"mode" json:"mode"`
	Concurrency int                 `bson:"concurrency" json:"concurrency"`
	Window      ScheduleWindow      `bson:"window" json:"window"`
	AlertDays   []int               `bson:"alert_days" json:"alert_days"`
	Enabled     bool                `bson:"enabled" json:"enabled"`
	LastRun     *time.Time          `bson:"last_run,omitempty" json:"last_run,omitempty"`
	NextRun     *time.Time          `bson:"next_run,omitempty" json:"next_run,omitempty"`
	CreatedAt   time.Time           `bson:"created_at" json:"created_at"`
	UpdatedAt   time.Time           `bson:"updated_at" json:"updated_at"`
}

// ScanRunStatus describes the outcome of a single scan run.
type ScanRunStatus string

const (
	ScanRunStatusRunning   ScanRunStatus = "running"
	ScanRunStatusCompleted ScanRunStatus = "completed"
	ScanRunStatusFailed    ScanRunStatus = "failed"
)

// ScanRun records a single execution of a ScheduledScan, including how many
// targets succeeded and failed.
type ScanRun struct {
	ID           primitive.ObjectID  `bson:"_id,omitempty" json:"id"`
	ScheduleID   primitive.ObjectID  `bson:"schedule_id" json:"schedule_id"`
	OrgID        primitive.ObjectID  `bson:"org_id" json:"org_id"`
	TeamID       *primitive.ObjectID `bson:"team_id,omitempty" json:"team_id,omitempty"`
	TriggeredBy  string              `bson:"triggered_by" json:"triggered_by"` // "scheduled" or "manual"
	Status       ScanRunStatus       `bson:"status" json:"status"`
	TotalTargets int                 `bson:"total_targets" json:"total_targets"`
	Successful   int                 `bson:"successful" json:"successful"`
	Failed       int                 `bson:"failed" json:"failed"`
	StartedAt    time.Time           `bson:"started_at" json:"started_at"`
	CompletedAt  *time.Time          `bson:"completed_at,omitempty" json:"completed_at,omitempty"`
	CreatedAt    time.Time           `bson:"created_at" json:"created_at"`
}

// AlertChannelType identifies the delivery mechanism for an alert channel.
type AlertChannelType string

const (
	// AlertChannelEmail delivers alerts via SMTP email.
	AlertChannelEmail AlertChannelType = "email"
	// AlertChannelWebhook delivers alerts via HTTP POST to a configured URL.
	AlertChannelWebhook AlertChannelType = "webhook"
)

// SMTPConfig holds the connection details for an SMTP mail server.
// Password is never serialized to JSON responses.
type SMTPConfig struct {
	Host        string `bson:"host" json:"host"`
	Port        int    `bson:"port" json:"port"`
	Username    string `bson:"username" json:"username"`
	Password    string `bson:"password" json:"-"`
	FromAddress string `bson:"from_address" json:"from_address"`
	FromName    string `bson:"from_name" json:"from_name"`
	TLS         bool   `bson:"tls" json:"tls"`
}

// WebhookConfig holds the delivery details for a webhook alert channel.
// Secret is never serialized to JSON responses; it is used to sign payloads
// with HMAC-SHA256 in the X-Sage-Signature header.
type WebhookConfig struct {
	URL     string            `bson:"url" json:"url"`
	Secret  string            `bson:"secret" json:"-"`
	Headers map[string]string `bson:"headers" json:"headers"`
}

// AlertChannel defines a destination for certificate alerts within an organization.
// Either SMTPConfig (for email channels) or WebhookConfig (for webhook channels)
// will be set, but not both.
type AlertChannel struct {
	ID            primitive.ObjectID  `bson:"_id,omitempty" json:"id"`
	OrgID         primitive.ObjectID  `bson:"org_id" json:"org_id"`
	TeamID        *primitive.ObjectID `bson:"team_id,omitempty" json:"team_id,omitempty"`
	Name          string              `bson:"name" json:"name"`
	Type          AlertChannelType    `bson:"type" json:"type"`
	SMTPConfig    *SMTPConfig         `bson:"smtp_config,omitempty" json:"smtp_config,omitempty"`
	WebhookConfig *WebhookConfig      `bson:"webhook_config,omitempty" json:"webhook_config,omitempty"`
	// Recipients holds destination email addresses for email channels.
	// Certificate owners and org admins are always included automatically.
	Recipients []string  `bson:"recipients,omitempty" json:"recipients,omitempty"`
	Enabled    bool      `bson:"enabled" json:"enabled"`
	CreatedAt  time.Time `bson:"created_at" json:"created_at"`
	UpdatedAt  time.Time `bson:"updated_at" json:"updated_at"`
}

// AlertTrigger identifies the event that causes an alert rule to fire.
type AlertTrigger string

const (
	// AlertTriggerExpiry fires when a certificate crosses a days-before-expiry threshold.
	AlertTriggerExpiry AlertTrigger = "expiry"
	// AlertTriggerCertChange fires when a certificate's content changes between scans.
	AlertTriggerCertChange AlertTrigger = "cert_change"
	// AlertTriggerScanFailed fires when a scheduled scan cannot reach a target host.
	AlertTriggerScanFailed AlertTrigger = "scan_failed"
)

// AlertRule connects a ScheduledScan to an AlertChannel with a specific trigger condition.
// DaysBefore is only used when Trigger is AlertTriggerExpiry.
type AlertRule struct {
	ID         primitive.ObjectID  `bson:"_id,omitempty" json:"id"`
	OrgID      primitive.ObjectID  `bson:"org_id" json:"org_id"`
	TeamID     *primitive.ObjectID `bson:"team_id,omitempty" json:"team_id,omitempty"`
	ScheduleID primitive.ObjectID  `bson:"schedule_id" json:"schedule_id"`
	ChannelID  primitive.ObjectID  `bson:"channel_id" json:"channel_id"`
	Trigger    AlertTrigger        `bson:"trigger" json:"trigger"`
	DaysBefore []int               `bson:"days_before" json:"days_before"`
	Enabled    bool                `bson:"enabled" json:"enabled"`
	CreatedAt  time.Time           `bson:"created_at" json:"created_at"`
	UpdatedAt  time.Time           `bson:"updated_at" json:"updated_at"`
}

// CertAlert records that an alert was fired for a specific certificate and threshold.
// ResolvedAt is set when the certificate is renewed (more than 90 days remaining),
// which resets the alert state so it can fire again on the next expiry cycle.
type CertAlert struct {
	ID            primitive.ObjectID  `bson:"_id,omitempty" json:"id"`
	OrgID         primitive.ObjectID  `bson:"org_id" json:"org_id"`
	TeamID        *primitive.ObjectID `bson:"team_id,omitempty" json:"team_id,omitempty"`
	Hostname      string              `bson:"hostname" json:"hostname"`
	ThresholdDays int                 `bson:"threshold_days" json:"threshold_days"`
	AlertedAt     time.Time           `bson:"alerted_at" json:"alerted_at"`
	ResolvedAt    *time.Time          `bson:"resolved_at,omitempty" json:"resolved_at,omitempty"`
	CreatedAt     time.Time           `bson:"created_at" json:"created_at"`
}

// PlatformConfig holds organization-wide settings managed by super admins.
// Currently this includes the fallback SMTP configuration used when an
// alert channel has no channel-specific SMTP config.
type PlatformConfig struct {
	ID         primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	SMTPConfig SMTPConfig         `bson:"smtp_config" json:"smtp_config"`
	UpdatedAt  time.Time          `bson:"updated_at" json:"updated_at"`
}

// Exclusion prevents a hostname, IP address, or CIDR range from being scanned
// within an organization or team scope.
type Exclusion struct {
	ID        primitive.ObjectID  `bson:"_id,omitempty" json:"id"`
	OrgID     primitive.ObjectID  `bson:"org_id" json:"org_id"`
	TeamID    *primitive.ObjectID `bson:"team_id,omitempty" json:"team_id,omitempty"`
	Value     string              `bson:"value" json:"value"`
	Type      string              `bson:"type" json:"type"` // "hostname", "ip", "cidr"
	Reason    string              `bson:"reason" json:"reason"`
	CreatedBy string              `bson:"created_by" json:"created_by"`
	CreatedAt time.Time           `bson:"created_at" json:"created_at"`
}