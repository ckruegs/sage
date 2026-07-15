// Package handlers contains Gin HTTP handler implementations for all Sage
// REST API endpoints.
package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"

	"sage/internal/audit"
	"sage/internal/database"
	"sage/internal/models"
)

// ExclusionHandler handles endpoints for managing scan exclusions within
// an organization. Exclusions prevent specific hostnames, IPs, or CIDR
// ranges from being scanned.
type ExclusionHandler struct {
	exclusionRepo *database.ExclusionRepository
	auditLogger   *audit.Logger
}

// NewExclusionHandler creates an ExclusionHandler wired to the given dependencies.
func NewExclusionHandler(exclusionRepo *database.ExclusionRepository, auditLogger *audit.Logger) *ExclusionHandler {
	return &ExclusionHandler{exclusionRepo: exclusionRepo, auditLogger: auditLogger}
}

// ListExclusions handles GET /api/orgs/:org_id/exclusions.
// Returns all scan exclusions for the organization.
func (h *ExclusionHandler) ListExclusions(c *gin.Context) {
	claims := claimsFromContext(c)
	if claims == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	orgID, err := primitive.ObjectIDFromHex(c.Param("org_id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid org_id"})
		return
	}

	if !claims.IsSuperAdmin && claims.OrgID != orgID.Hex() {
		c.JSON(http.StatusForbidden, gin.H{"error": "access denied"})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	exclusions, err := h.exclusionRepo.List(ctx, orgID, nil)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, exclusions)
}

// CreateExclusion handles POST /api/orgs/:org_id/exclusions.
// Adds a new hostname, IP, or CIDR exclusion for the organization.
func (h *ExclusionHandler) CreateExclusion(c *gin.Context) {
	claims := claimsFromContext(c)
	if claims == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	orgID, err := primitive.ObjectIDFromHex(c.Param("org_id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid org_id"})
		return
	}

	if !claims.IsSuperAdmin && claims.OrgID != orgID.Hex() {
		c.JSON(http.StatusForbidden, gin.H{"error": "access denied"})
		return
	}

	var req struct {
		Value  string `json:"value" binding:"required"`
		Type   string `json:"type"`
		Reason string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	exclusion := buildExclusion(orgID, claims.UserID, req.Value, req.Type, req.Reason)
	created, err := h.exclusionRepo.Create(ctx, exclusion)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	h.auditLogger.LogAsync(audit.Entry{
		Action:     "exclusion.created",
		ActorID:    claims.UserID,
		OrgID:      orgID.Hex(),
		TargetID:   created.ID.Hex(),
		TargetType: "exclusion",
		IPAddress:  c.ClientIP(),
	})

	c.JSON(http.StatusCreated, created)
}

// DeleteExclusion handles DELETE /api/orgs/:org_id/exclusions/:exclusion_id.
// Removes a scan exclusion by ID.
func (h *ExclusionHandler) DeleteExclusion(c *gin.Context) {
	claims := claimsFromContext(c)
	if claims == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	exclusionID, err := primitive.ObjectIDFromHex(c.Param("exclusion_id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid exclusion_id"})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := h.exclusionRepo.Delete(ctx, exclusionID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	h.auditLogger.LogAsync(audit.Entry{
		Action:     "exclusion.deleted",
		ActorID:    claims.UserID,
		OrgID:      c.Param("org_id"),
		TargetID:   exclusionID.Hex(),
		TargetType: "exclusion",
		IPAddress:  c.ClientIP(),
	})

	c.JSON(http.StatusOK, gin.H{"message": "exclusion deleted"})
}

// buildExclusion constructs an Exclusion model from the provided parameters,
// inferring the type from the value if not explicitly supplied.
func buildExclusion(orgID primitive.ObjectID, createdBy, value, exclusionType, reason string) *models.Exclusion {
	if exclusionType == "" {
		exclusionType = inferExclusionType(value)
	}
	return &models.Exclusion{
		OrgID:     orgID,
		Value:     value,
		Type:      exclusionType,
		Reason:    reason,
		CreatedBy: createdBy,
	}
}

// inferExclusionType guesses the exclusion type from the value format:
// CIDR notation → "cidr", bare IP address → "ip", everything else → "hostname".
func inferExclusionType(value string) string {
	if len(value) > 0 && (value[0] >= '0' && value[0] <= '9') {
		if contains(value, "/") {
			return "cidr"
		}
		return "ip"
	}
	return "hostname"
}

// contains is a simple substring check helper.
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 ||
		(len(s) > 0 && findSubstring(s, substr)))
}

// findSubstring checks if substr appears anywhere in s.
func findSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}