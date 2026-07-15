// Package database provides MongoDB repository functions for certificate records.
// All functions accept a context for timeout and cancellation control.
package database

import (
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	log "github.com/sirupsen/logrus"

	"sage/internal/models"
)

// Stats holds aggregate certificate counts for a dashboard summary.
type Stats struct {
	Total       int `json:"total_hosts"`
	Valid       int `json:"valid"`
	ExpiringSoon int `json:"expiring_soon"`
	Expired     int `json:"expired"`
}

// NewClient creates and verifies a MongoDB client using the given URI.
// It pings the server to confirm connectivity before returning.
func NewClient(ctx context.Context, uri string) (*mongo.Client, error) {
	opts := options.Client().ApplyURI(uri)
	client, err := mongo.Connect(ctx, opts)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to MongoDB: %w", err)
	}
	if err := client.Ping(ctx, nil); err != nil {
		return nil, fmt.Errorf("failed to ping MongoDB: %w", err)
	}
	return client, nil
}

// UpsertCertificate stores or updates a certificate record scoped to an org and team.
// One document is maintained per unique hostname + org + team combination.
// IP addresses are accumulated with $addToSet to prevent duplication across scans.
//
// Ownership fields (ownerID, ownerTeamID, ownerUsername, ownerEmail, ownerTeamName)
// are only written on the first insert via $setOnInsert — rescanning a host never
// overwrites existing ownership.
func UpsertCertificate(ctx context.Context, client *mongo.Client, dbName, collection string, orgID primitive.ObjectID, teamID *primitive.ObjectID, hostname, ip string, certs []models.Certificate, ownerID *primitive.ObjectID, ownerTeamID *primitive.ObjectID, ownerUsername string, ownerEmail string, ownerTeamName string) error {
	coll := client.Database(dbName).Collection(collection)

	filter := bson.M{
		"hostname": hostname,
		"org_id":   orgID,
	}
	if teamID != nil {
		filter["team_id"] = teamID
	}

	now := time.Now()

	setOnInsert := bson.M{
		"org_id":                   orgID,
		"team_id":                  teamID,
		"metadata.first_scan_time": now,
		"metadata.cert_changed":    false,
		"created_at":               now,
	}
	if ownerID != nil {
		setOnInsert["owner_id"] = ownerID
		setOnInsert["owner_username"] = ownerUsername
		setOnInsert["owner_email"] = ownerEmail
	}
	if ownerTeamID != nil {
		setOnInsert["owner_team_id"] = ownerTeamID
		setOnInsert["owner_team_name"] = ownerTeamName
	}

	update := bson.M{
		"$set": bson.M{
			"scan_time":    now,
			"certificates": certs,
			"updated_at":   now,
		},
		"$addToSet": bson.M{
			"ips": ip,
		},
		"$inc": bson.M{
			"metadata.scan_count": 1,
		},
		"$setOnInsert": setOnInsert,
	}

	opts := options.Update().SetUpsert(true)
	result, err := coll.UpdateOne(ctx, filter, update, opts)
	if err != nil {
		return err
	}

	if result.UpsertedCount > 0 {
		log.WithField("hostname", hostname).Info("Created new certificate record")
	} else {
		log.WithField("hostname", hostname).Debug("Updated existing certificate record")
	}

	return nil
}

// GetAllCertificates returns all certificate records visible to the given claims,
// optionally filtered by team. Super admins may pass an org_id query parameter
// to scope results to a specific organization.
func GetAllCertificates(ctx context.Context, client *mongo.Client, dbName, collection string, claims *models.Claims, teamID *primitive.ObjectID) ([]models.CertificateRecord, error) {
	coll := client.Database(dbName).Collection(collection)

	filter := buildScopeFilter(claims, teamID)

	cursor, err := coll.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "hostname", Value: 1}}))
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var records []models.CertificateRecord
	if err := cursor.All(ctx, &records); err != nil {
		return nil, err
	}
	return records, nil
}

// GetCertificateByHostname returns the certificate record for a specific hostname
// within the scope defined by claims and teamID. Returns an error if not found.
func GetCertificateByHostname(ctx context.Context, client *mongo.Client, dbName, collection, hostname string, claims *models.Claims, teamID *primitive.ObjectID) (*models.CertificateRecord, error) {
	coll := client.Database(dbName).Collection(collection)

	filter := buildScopeFilter(claims, teamID)
	filter["hostname"] = hostname

	var record models.CertificateRecord
	if err := coll.FindOne(ctx, filter).Decode(&record); err != nil {
		return nil, err
	}
	return &record, nil
}

// DeleteCertificate removes the certificate record for hostname within the
// scope defined by claims. Returns an error if the record is not found.
func DeleteCertificate(ctx context.Context, client *mongo.Client, dbName, collection, hostname string, claims *models.Claims) error {
	coll := client.Database(dbName).Collection(collection)

	filter := buildScopeFilter(claims, nil)
	filter["hostname"] = hostname

	result, err := coll.DeleteOne(ctx, filter)
	if err != nil {
		return err
	}
	if result.DeletedCount == 0 {
		return fmt.Errorf("certificate not found")
	}
	return nil
}

// GetAllCertificatesForAlerts returns all certificate records across all organizations.
// This is used by the daily alert evaluation job, which runs independently of
// any user session and therefore has no org scope restriction.
func GetAllCertificatesForAlerts(ctx context.Context, client *mongo.Client, dbName, collection string) ([]models.CertificateRecord, error) {
	coll := client.Database(dbName).Collection(collection)

	cursor, err := coll.Find(ctx, bson.M{}, options.Find().SetSort(bson.D{{Key: "org_id", Value: 1}}))
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var records []models.CertificateRecord
	if err := cursor.All(ctx, &records); err != nil {
		return nil, err
	}
	return records, nil
}

// ClaimCertificate assigns ownership of an unclaimed certificate record to
// either a user or a team. It returns an error if the record is already
// claimed (either owner_id or owner_team_id is set) or if the record is
// not found within the caller's scope.
func ClaimCertificate(ctx context.Context, client *mongo.Client, dbName, collection, hostname string, claims *models.Claims, scopeTeamID *primitive.ObjectID, ownerType string, ownerUserID, ownerTeamID primitive.ObjectID, ownerUsername string, ownerEmail string, ownerTeamName string) error {
	coll := client.Database(dbName).Collection(collection)

	filter := buildScopeFilter(claims, scopeTeamID)
	filter["hostname"] = hostname
	filter["owner_id"] = bson.M{"$exists": false}
	filter["owner_team_id"] = bson.M{"$exists": false}

	set := bson.M{"updated_at": time.Now()}
	switch ownerType {
	case "user":
		set["owner_id"] = ownerUserID
		set["owner_username"] = ownerUsername
		set["owner_email"] = ownerEmail
	case "team":
		set["owner_team_id"] = ownerTeamID
		set["owner_team_name"] = ownerTeamName
	default:
		return fmt.Errorf("invalid owner type: %s", ownerType)
	}

	result, err := coll.UpdateOne(ctx, filter, bson.M{"$set": set})
	if err != nil {
		return err
	}
	if result.MatchedCount == 0 {
		return fmt.Errorf("certificate not found or already claimed")
	}
	return nil
}

// UnclaimCertificate removes all ownership fields from a certificate record,
// returning it to unclaimed status. The caller must be the current owner,
// a member of the owning team, or an admin — enforced via CanModifyCertificate.
func UnclaimCertificate(ctx context.Context, client *mongo.Client, dbName, collection, hostname string, claims *models.Claims, scopeTeamID *primitive.ObjectID, userTeamIDs []primitive.ObjectID) error {
	coll := client.Database(dbName).Collection(collection)

	filter := buildScopeFilter(claims, scopeTeamID)
	filter["hostname"] = hostname

	var record models.CertificateRecord
	if err := coll.FindOne(ctx, filter).Decode(&record); err != nil {
		return fmt.Errorf("certificate not found")
	}

	if !CanModifyCertificate(&record, claims, userTeamIDs) {
		return fmt.Errorf("you do not have permission to unclaim this certificate")
	}

	_, err := coll.UpdateOne(ctx, filter, bson.M{
		"$unset": bson.M{
			"owner_id":        "",
			"owner_team_id":   "",
			"owner_username":  "",
			"owner_email":     "",
			"owner_team_name": "",
		},
		"$set": bson.M{"updated_at": time.Now()},
	})
	return err
}

// AssignCertificate sets ownership of a certificate record to a specific user
// or team, overwriting any existing ownership. Unlike ClaimCertificate, it does
// not require the record to be unclaimed. Only admins should call this function.
func AssignCertificate(ctx context.Context, client *mongo.Client, dbName, collection, hostname string, claims *models.Claims, scopeTeamID *primitive.ObjectID, ownerType string, ownerUserID primitive.ObjectID, ownerUsername, ownerEmail string, ownerTeamID primitive.ObjectID, ownerTeamName string) error {
	coll := client.Database(dbName).Collection(collection)

	filter := bson.M{"hostname": hostname}
	if !claims.IsSuperAdmin {
		orgID, err := primitive.ObjectIDFromHex(claims.OrgID)
		if err != nil {
			return fmt.Errorf("invalid org_id in claims")
		}
		filter["org_id"] = orgID
	}

	set := bson.M{
		"updated_at":     time.Now(),
		"owner_id":       nil,
		"owner_team_id":  nil,
		"owner_username": "",
		"owner_email":    "",
		"owner_team_name": "",
	}

	switch ownerType {
	case "user":
		set["owner_id"] = ownerUserID
		set["owner_username"] = ownerUsername
		set["owner_email"] = ownerEmail
	case "team":
		set["owner_team_id"] = ownerTeamID
		set["owner_team_name"] = ownerTeamName
	default:
		return fmt.Errorf("invalid owner type: %s", ownerType)
	}

	result, err := coll.UpdateOne(ctx, filter, bson.M{"$set": set})
	if err != nil {
		return err
	}
	if result.MatchedCount == 0 {
		return fmt.Errorf("certificate not found")
	}
	return nil
}

// CanModifyCertificate reports whether the given claims have permission to
// modify (edit, delete, or unclaim) a certificate record.
//
// Permission is granted when:
//   - The caller is a super admin or org admin (always bypasses ownership)
//   - The record is owned by a team the caller belongs to (via userTeamIDs)
//
// Unclaimed records cannot be modified by non-admins — they must be claimed first.
func CanModifyCertificate(record *models.CertificateRecord, claims *models.Claims, userTeamIDs []primitive.ObjectID) bool {
	if claims.IsSuperAdmin {
		return true
	}

	for _, role := range claims.Roles {
		if role == string(models.RoleOrgAdmin) || role == string(models.RoleTeamAdmin) {
			return true
		}
	}

	if record.OwnerTeamID != nil {
		for _, tid := range userTeamIDs {
			if tid == *record.OwnerTeamID {
				return true
			}
		}
		return false
	}

	// Unclaimed — only admins (handled above) may modify
	return false
}

// buildScopeFilter constructs a MongoDB filter that restricts certificate
// queries to the organization and optional team visible to the given claims.
// Super admins see all records unless a specific OrgID is set on their claims.
func buildScopeFilter(claims *models.Claims, teamID *primitive.ObjectID) bson.M {
	filter := bson.M{}

	if !claims.IsSuperAdmin {
		orgID, err := primitive.ObjectIDFromHex(claims.OrgID)
		if err == nil {
			filter["org_id"] = orgID
		}
	} else if claims.OrgID != "" && claims.OrgID != "super_admin" {
		orgID, err := primitive.ObjectIDFromHex(claims.OrgID)
		if err == nil {
			filter["org_id"] = orgID
		}
	}

	if teamID != nil {
		filter["team_id"] = teamID
	}

	return filter
}

// GetStats returns aggregate certificate counts scoped to the given claims and team.
// ExpiringSoon counts certs expiring within 30 days; Valid counts those with more than
// 30 days remaining; Expired counts certs past their NotAfter date.
func GetStats(ctx context.Context, client *mongo.Client, dbName, collection string, claims *models.Claims, teamID *primitive.ObjectID) (*Stats, error) {
	records, err := GetAllCertificates(ctx, client, dbName, collection, claims, teamID)
	if err != nil {
		return nil, err
	}

	now := time.Now().Unix()
	stats := &Stats{Total: len(records)}

	for _, r := range records {
		if len(r.Certificates) == 0 {
			continue
		}
		notAfter := r.Certificates[0].NotAfter
		if notAfter < now {
			stats.Expired++
		} else if notAfter < now+30*86400 {
			stats.ExpiringSoon++
		} else {
			stats.Valid++
		}
	}

	return stats, nil
}