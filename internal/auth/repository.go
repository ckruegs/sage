// Package auth provides JWT generation and verification, password hashing,
// token revocation via Redis, and the Gin authentication middleware.
package auth

import (
	"context"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"golang.org/x/crypto/bcrypt"

	"sage/internal/models"
)

const (
	usersCollection       = "users"
	membershipsCollection = "user_team_memberships"
)

// Repository provides access to user and membership data in MongoDB.
type Repository struct {
	client *mongo.Client
	dbName string
}

// NewRepository creates a new auth Repository backed by the given MongoDB client.
func NewRepository(client *mongo.Client, dbName string) *Repository {
	return &Repository{client: client, dbName: dbName}
}

// coll returns a handle to the named collection in the repository's database.
func (r *Repository) coll(name string) *mongo.Collection {
	return r.client.Database(r.dbName).Collection(name)
}

// EnsureIndexes creates the required MongoDB indexes for users and memberships
// if they do not already exist. Safe to call on every startup.
func (r *Repository) EnsureIndexes(ctx context.Context) error {
	_, err := r.coll(usersCollection).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "username", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
		{
			Keys:    bson.D{{Key: "email", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
	})
	return err
}

// CreateUser hashes the given password and inserts a new user document.
// If isSuperAdmin is false and the org is not NilObjectID, an org-level
// team_user membership is also auto-created so the user can access read
// routes immediately without manual team assignment.
func (r *Repository) CreateUser(ctx context.Context, orgID primitive.ObjectID, username, email, password string, isSuperAdmin bool) (*models.User, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	user := &models.User{
		ID:           primitive.NewObjectID(),
		OrgID:        orgID,
		Username:     username,
		Email:        email,
		PasswordHash: string(hash),
		IsSuperAdmin: isSuperAdmin,
		IsActive:     true,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	_, err = r.coll(usersCollection).InsertOne(ctx, user)
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return nil, errors.New("username or email already exists")
		}
		return nil, err
	}

	// Auto-assign org-level team_user membership so the user can access
	// read-only routes immediately without needing manual team assignment.
	if !isSuperAdmin && orgID != primitive.NilObjectID {
		membership := &models.UserTeamMembership{
			ID:        primitive.NewObjectID(),
			UserID:    user.ID,
			TeamID:    nil,
			OrgID:     orgID,
			Role:      models.RoleTeamUser,
			CreatedAt: now,
			UpdatedAt: now,
		}
		_, _ = r.coll(membershipsCollection).InsertOne(ctx, membership)
	}

	return user, nil
}

// FindByUsername returns the user with the given username, or an error if not found.
func (r *Repository) FindByUsername(ctx context.Context, username string) (*models.User, error) {
	var user models.User
	err := r.coll(usersCollection).FindOne(ctx, bson.M{"username": username}).Decode(&user)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// FindByID returns the user with the given ObjectID, or an error if not found.
func (r *Repository) FindByID(ctx context.Context, userID primitive.ObjectID) (*models.User, error) {
	var user models.User
	err := r.coll(usersCollection).FindOne(ctx, bson.M{"_id": userID}).Decode(&user)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// VerifyPassword reports whether the given plaintext password matches the
// bcrypt hash stored on user.
func (r *Repository) VerifyPassword(user *models.User, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) == nil
}

// GetRolesForUser returns the distinct role strings held by the user across
// all their team and org memberships.
func (r *Repository) GetRolesForUser(ctx context.Context, userID primitive.ObjectID) ([]string, error) {
	cursor, err := r.coll(membershipsCollection).Find(ctx, bson.M{"user_id": userID})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var memberships []models.UserTeamMembership
	if err := cursor.All(ctx, &memberships); err != nil {
		return nil, err
	}

	seen := make(map[string]bool)
	var roles []string
	for _, m := range memberships {
		role := string(m.Role)
		if !seen[role] {
			seen[role] = true
			roles = append(roles, role)
		}
	}
	return roles, nil
}

// GetMemberships returns all team and org memberships for the given user.
func (r *Repository) GetMemberships(ctx context.Context, userID primitive.ObjectID) ([]models.UserTeamMembership, error) {
	cursor, err := r.coll(membershipsCollection).Find(ctx, bson.M{"user_id": userID})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var memberships []models.UserTeamMembership
	if err := cursor.All(ctx, &memberships); err != nil {
		return nil, err
	}
	return memberships, nil
}

// AddMembership inserts a new team or org membership for the user.
// Returns an error if the membership already exists (duplicate key).
func (r *Repository) AddMembership(ctx context.Context, userID, orgID primitive.ObjectID, teamID *primitive.ObjectID, role models.Role) (*models.UserTeamMembership, error) {
	now := time.Now()
	m := &models.UserTeamMembership{
		ID:        primitive.NewObjectID(),
		UserID:    userID,
		TeamID:    teamID,
		OrgID:     orgID,
		Role:      role,
		CreatedAt: now,
		UpdatedAt: now,
	}
	_, err := r.coll(membershipsCollection).InsertOne(ctx, m)
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return nil, errors.New("membership already exists")
		}
		return nil, err
	}
	return m, nil
}

// RemoveMembership deletes the membership linking userID to teamID within orgID.
func (r *Repository) RemoveMembership(ctx context.Context, userID, orgID primitive.ObjectID, teamID *primitive.ObjectID) error {
	filter := bson.M{
		"user_id": userID,
		"org_id":  orgID,
		"team_id": teamID,
	}
	_, err := r.coll(membershipsCollection).DeleteOne(ctx, filter)
	return err
}

// ListUsersByOrg returns all users belonging to the given organization,
// ordered by username.
func (r *Repository) ListUsersByOrg(ctx context.Context, orgID primitive.ObjectID) ([]models.User, error) {
	cursor, err := r.coll(usersCollection).Find(ctx,
		bson.M{"org_id": orgID},
		options.Find().SetSort(bson.D{{Key: "username", Value: 1}}),
	)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var users []models.User
	if err := cursor.All(ctx, &users); err != nil {
		return nil, err
	}
	return users, nil
}

// DeactivateUser sets is_active to false, preventing the user from logging in.
func (r *Repository) DeactivateUser(ctx context.Context, userID primitive.ObjectID) error {
	_, err := r.coll(usersCollection).UpdateOne(ctx,
		bson.M{"_id": userID},
		bson.M{"$set": bson.M{
			"is_active":  false,
			"updated_at": time.Now(),
		}},
	)
	return err
}

// ActivateUser sets is_active to true, restoring the user's login access.
func (r *Repository) ActivateUser(ctx context.Context, userID primitive.ObjectID) error {
	_, err := r.coll(usersCollection).UpdateOne(ctx,
		bson.M{"_id": userID},
		bson.M{"$set": bson.M{
			"is_active":  true,
			"updated_at": time.Now(),
		}},
	)
	return err
}

// DeleteUser permanently removes the user document from the database.
func (r *Repository) DeleteUser(ctx context.Context, userID primitive.ObjectID) error {
	_, err := r.coll(usersCollection).DeleteOne(ctx, bson.M{"_id": userID})
	return err
}

// UpdatePassword hashes and stores a new password for the given user.
func (r *Repository) UpdatePassword(ctx context.Context, userID primitive.ObjectID, newPassword string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = r.coll(usersCollection).UpdateOne(ctx,
		bson.M{"_id": userID},
		bson.M{"$set": bson.M{
			"password_hash": string(hash),
			"updated_at":    time.Now(),
		}},
	)
	return err
}

// GetPrimaryTeam returns the earliest team membership with a non-nil TeamID
// for the given user. Used to auto-assign certificate ownership on scan.
func (r *Repository) GetPrimaryTeam(ctx context.Context, userID primitive.ObjectID) (*models.UserTeamMembership, error) {
	var membership models.UserTeamMembership
	err := r.coll(membershipsCollection).FindOne(ctx,
		bson.M{
			"user_id": userID,
			"team_id": bson.M{"$ne": nil},
		},
		options.FindOne().SetSort(bson.D{{Key: "created_at", Value: 1}}),
	).Decode(&membership)
	if err != nil {
		return nil, err
	}
	return &membership, nil
}

// GetOrgAdminEmails returns email addresses of all active org_admin members
// of the given organization, for use in alert recipient assembly.
func (r *Repository) GetOrgAdminEmails(ctx context.Context, orgID primitive.ObjectID) ([]string, error) {
	cursor, err := r.coll(membershipsCollection).Find(ctx, bson.M{
		"org_id": orgID,
		"role":   models.RoleOrgAdmin,
	})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var memberships []models.UserTeamMembership
	if err := cursor.All(ctx, &memberships); err != nil {
		return nil, err
	}

	var emails []string
	for _, m := range memberships {
		user, err := r.FindByID(ctx, m.UserID)
		if err != nil || !user.IsActive {
			continue
		}
		if user.Email != "" {
			emails = append(emails, user.Email)
		}
	}
	return emails, nil
}

// GetTeamMemberEmails returns email addresses of all active members of the
// given team, for use in alert recipient assembly.
func (r *Repository) GetTeamMemberEmails(ctx context.Context, teamID primitive.ObjectID) ([]string, error) {
	cursor, err := r.coll(membershipsCollection).Find(ctx, bson.M{
		"team_id": teamID,
	})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var memberships []models.UserTeamMembership
	if err := cursor.All(ctx, &memberships); err != nil {
		return nil, err
	}

	var emails []string
	for _, m := range memberships {
		user, err := r.FindByID(ctx, m.UserID)
		if err != nil || !user.IsActive {
			continue
		}
		if user.Email != "" {
			emails = append(emails, user.Email)
		}
	}
	return emails, nil
}