// Package database provides MongoDB repository implementations for all
// Sage data models.
package database

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"

	"sage/internal/models"
)

// ExclusionRepository provides CRUD operations for scan exclusions.
// Exclusions prevent specific hostnames, IPs, or CIDR ranges from being
// scanned within an organization or team scope.
type ExclusionRepository struct {
	client *mongo.Client
	dbName string
}

// NewExclusionRepository creates an ExclusionRepository backed by the given
// MongoDB client.
func NewExclusionRepository(client *mongo.Client, dbName string) *ExclusionRepository {
	return &ExclusionRepository{client: client, dbName: dbName}
}

// coll returns a handle to the exclusions collection.
func (r *ExclusionRepository) coll() *mongo.Collection {
	return r.client.Database(r.dbName).Collection("exclusions")
}

// Create inserts a new exclusion document and returns it with its generated ID.
func (r *ExclusionRepository) Create(ctx context.Context, e *models.Exclusion) (*models.Exclusion, error) {
	e.ID = primitive.NewObjectID()
	e.CreatedAt = time.Now()
	_, err := r.coll().InsertOne(ctx, e)
	if err != nil {
		return nil, err
	}
	return e, nil
}

// List returns all exclusions for the given org, optionally filtered by team.
func (r *ExclusionRepository) List(ctx context.Context, orgID primitive.ObjectID, teamID *primitive.ObjectID) ([]models.Exclusion, error) {
	filter := bson.M{"org_id": orgID}
	if teamID != nil {
		filter["team_id"] = teamID
	}
	cursor, err := r.coll().Find(ctx, filter)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	var exclusions []models.Exclusion
	if err := cursor.All(ctx, &exclusions); err != nil {
		return nil, err
	}
	return exclusions, nil
}

// ListAllForOrg returns all exclusions for the given organization regardless
// of team, used when building the full exclusion set for a scheduled scan.
func (r *ExclusionRepository) ListAllForOrg(ctx context.Context, orgID primitive.ObjectID) ([]models.Exclusion, error) {
	cursor, err := r.coll().Find(ctx, bson.M{"org_id": orgID})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	var exclusions []models.Exclusion
	if err := cursor.All(ctx, &exclusions); err != nil {
		return nil, err
	}
	return exclusions, nil
}

// IsExcluded reports whether the given value (hostname, IP, or CIDR) is
// on the exclusion list for the given organization.
func (r *ExclusionRepository) IsExcluded(ctx context.Context, orgID primitive.ObjectID, value string) (bool, error) {
	count, err := r.coll().CountDocuments(ctx, bson.M{
		"org_id": orgID,
		"value":  value,
	})
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// Delete removes the exclusion with the given ID.
func (r *ExclusionRepository) Delete(ctx context.Context, id primitive.ObjectID) error {
	_, err := r.coll().DeleteOne(ctx, bson.M{"_id": id})
	return err
}

// EnsureIndexes creates indexes on org_id and the composite org_id + value
// for efficient exclusion lookups during scanning.
func (r *ExclusionRepository) EnsureIndexes(ctx context.Context) error {
	_, err := r.coll().Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "org_id", Value: 1}}},
		{Keys: bson.D{{Key: "org_id", Value: 1}, {Key: "value", Value: 1}}},
	})
	return err
}