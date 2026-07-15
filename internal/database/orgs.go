// Package database provides MongoDB repository implementations for all
// Sage data models. Each repository is scoped to a single MongoDB database
// and exposes methods that accept a context for timeout and cancellation.
package database

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"sage/internal/models"
)

const (
	orgsCollection        = "organizations"
	teamsCollection       = "teams"
	membershipsCollection = "user_team_memberships"
	usersCollection       = "users"
)

// OrgRepository provides CRUD operations for organizations, teams, and memberships.
type OrgRepository struct {
	client *mongo.Client
	dbName string
}

// NewOrgRepository creates an OrgRepository backed by the given MongoDB client.
func NewOrgRepository(client *mongo.Client, dbName string) *OrgRepository {
	return &OrgRepository{client: client, dbName: dbName}
}

// EnsureIndexes creates required MongoDB indexes for the organizations and
// teams collections if they do not already exist. Safe to call on every startup.
func (r *OrgRepository) EnsureIndexes(ctx context.Context) error {
	_, err := r.client.Database(r.dbName).Collection(orgsCollection).Indexes().CreateOne(ctx,
		mongo.IndexModel{
			Keys:    bson.D{{Key: "domain", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
	)
	return err
}

// CreateOrg inserts a new organization document and returns the created record.
func (r *OrgRepository) CreateOrg(ctx context.Context, name, domain string) (*models.Organization, error) {
	now := time.Now()
	org := &models.Organization{
		ID:        primitive.NewObjectID(),
		Name:      name,
		Domain:    domain,
		CreatedAt: now,
		UpdatedAt: now,
	}
	_, err := r.client.Database(r.dbName).Collection(orgsCollection).InsertOne(ctx, org)
	if err != nil {
		return nil, err
	}
	return org, nil
}

// GetOrgByID returns the organization with the given ID.
func (r *OrgRepository) GetOrgByID(ctx context.Context, orgID primitive.ObjectID) (*models.Organization, error) {
	var org models.Organization
	err := r.client.Database(r.dbName).Collection(orgsCollection).
		FindOne(ctx, bson.M{"_id": orgID}).Decode(&org)
	if err != nil {
		return nil, err
	}
	return &org, nil
}

// ListOrgs returns all organizations ordered by name.
func (r *OrgRepository) ListOrgs(ctx context.Context) ([]models.Organization, error) {
	cursor, err := r.client.Database(r.dbName).Collection(orgsCollection).Find(
		ctx,
		bson.M{},
		options.Find().SetSort(bson.D{{Key: "name", Value: 1}}),
	)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var orgs []models.Organization
	if err := cursor.All(ctx, &orgs); err != nil {
		return nil, err
	}
	return orgs, nil
}

// DeleteOrg removes the organization document with the given ID.
func (r *OrgRepository) DeleteOrg(ctx context.Context, orgID primitive.ObjectID) error {
	_, err := r.client.Database(r.dbName).Collection(orgsCollection).
		DeleteOne(ctx, bson.M{"_id": orgID})
	return err
}

// CreateTeam inserts a new team document within the given organization.
func (r *OrgRepository) CreateTeam(ctx context.Context, orgID primitive.ObjectID, name, description string) (*models.Team, error) {
	now := time.Now()
	team := &models.Team{
		ID:          primitive.NewObjectID(),
		OrgID:       orgID,
		Name:        name,
		Description: description,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	_, err := r.client.Database(r.dbName).Collection(teamsCollection).InsertOne(ctx, team)
	if err != nil {
		return nil, err
	}
	return team, nil
}

// GetTeamsByOrg returns all teams belonging to the given organization, ordered by name.
func (r *OrgRepository) GetTeamsByOrg(ctx context.Context, orgID primitive.ObjectID) ([]models.Team, error) {
	cursor, err := r.client.Database(r.dbName).Collection(teamsCollection).Find(
		ctx,
		bson.M{"org_id": orgID},
		options.Find().SetSort(bson.D{{Key: "name", Value: 1}}),
	)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var teams []models.Team
	if err := cursor.All(ctx, &teams); err != nil {
		return nil, err
	}
	return teams, nil
}

// GetTeam returns a single team by ID.
func (r *OrgRepository) GetTeam(ctx context.Context, teamID primitive.ObjectID) (*models.Team, error) {
	var team models.Team
	err := r.client.Database(r.dbName).Collection(teamsCollection).
		FindOne(ctx, bson.M{"_id": teamID}).Decode(&team)
	if err != nil {
		return nil, err
	}
	return &team, nil
}

// DeleteTeam removes the team document with the given ID.
func (r *OrgRepository) DeleteTeam(ctx context.Context, teamID primitive.ObjectID) error {
	_, err := r.client.Database(r.dbName).Collection(teamsCollection).
		DeleteOne(ctx, bson.M{"_id": teamID})
	return err
}

// GetTeamMembers returns all users who are members of the given team,
// by joining team memberships with the users collection.
func (r *OrgRepository) GetTeamMembers(ctx context.Context, orgID, teamID primitive.ObjectID) ([]models.User, error) {
	cursor, err := r.client.Database(r.dbName).Collection(membershipsCollection).Find(ctx, bson.M{
		"org_id":  orgID,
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

	var users []models.User
	for _, m := range memberships {
		var u models.User
		err := r.client.Database(r.dbName).Collection(usersCollection).
			FindOne(ctx, bson.M{"_id": m.UserID}).Decode(&u)
		if err != nil {
			continue
		}
		users = append(users, u)
	}
	return users, nil
}