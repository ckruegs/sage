// Package audit provides structured audit logging for security-relevant
// actions within Sage. Entries are written asynchronously to MongoDB so
// that logging never blocks the request path.
package audit

import (
	"context"
	"time"

	log "github.com/sirupsen/logrus"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

// Action identifies the type of event being logged.
type Action string

const (
	// Authentication actions.
	ActionLogin       Action = "user_login"
	ActionLoginFailed Action = "user_login_failed"
	ActionLogout      Action = "user_logout"

	// User management actions.
	ActionUserCreated    Action = "user_created"
	ActionUserDeactivated Action = "user_deactivated"
	ActionUserActivated  Action = "user_activated"
	ActionUserDeleted    Action = "user_deleted"
	ActionPasswordChanged Action = "user_password_changed"

	// Organization and team actions.
	ActionOrgCreated  Action = "org_created"
	ActionOrgDeleted  Action = "org_deleted"
	ActionTeamCreated Action = "team_created"
	ActionTeamDeleted Action = "team_deleted"
	ActionMemberAdded   Action = "member_added"
	ActionMemberRemoved Action = "member_removed"

	// Certificate actions.
	ActionCertClaimed   Action = "certificate_claimed"
	ActionCertUnclaimed Action = "certificate_unclaimed"
	ActionCertAssigned  Action = "certificate_assigned"
	ActionCertDeleted   Action = "certificate_deleted"

	// Schedule actions.
	ActionScheduleCreated Action = "schedule_created"
	ActionScheduleDeleted Action = "schedule_deleted"
	ActionScheduleToggled Action = "schedule_toggled"
	ActionScheduleRun     Action = "schedule_run"
	ActionScanStarted Action = "scan_started"
)

// Entry is a single audit log record capturing who did what, when, and from
// where.
type Entry struct {
	ID         primitive.ObjectID     `bson:"_id,omitempty"`
	Action     Action                 `bson:"action"`
	ActorID    string                 `bson:"actor_id,omitempty"`
	ActorName  string                 `bson:"actor_name,omitempty"`
	OrgID      string                 `bson:"org_id,omitempty"`
	TargetID   string                 `bson:"target_id,omitempty"`
	TargetType string                 `bson:"target_type,omitempty"`
	IPAddress  string                 `bson:"ip_address,omitempty"`
	Details    map[string]interface{} `bson:"details,omitempty"`
	CreatedAt  time.Time              `bson:"created_at"`
}

// Logger writes audit entries asynchronously to MongoDB.
type Logger struct {
	client *mongo.Client
	dbName string
}

// NewLogger creates an audit Logger backed by the given MongoDB client.
func NewLogger(client *mongo.Client, dbName string) *Logger {
	return &Logger{client: client, dbName: dbName}
}

// LogAsync writes an audit entry to MongoDB in a background goroutine.
// Errors are logged via logrus but do not propagate to the caller.
func (l *Logger) LogAsync(entry Entry) {
	go func() {
		entry.ID = primitive.NewObjectID()
		entry.CreatedAt = time.Now()

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		_, err := l.client.Database(l.dbName).Collection("audit_logs").InsertOne(ctx, entry)
		if err != nil {
			log.WithError(err).Warn("Failed to write audit log entry")
		}
	}()
}