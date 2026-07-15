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
	"sage/internal/auth"
)

// UserHandler handles endpoints for managing individual user accounts.
type UserHandler struct {
	authRepo    *auth.Repository
	auditLogger *audit.Logger
}

// NewUserHandler creates a UserHandler wired to the given dependencies.
func NewUserHandler(authRepo *auth.Repository, auditLogger *audit.Logger) *UserHandler {
	return &UserHandler{authRepo: authRepo, auditLogger: auditLogger}
}

// ActivateUser handles PATCH /api/orgs/:org_id/users/:user_id/activate.
// Restores login access for a previously deactivated user.
func (h *UserHandler) ActivateUser(c *gin.Context) {
	claims := claimsFromContext(c)
	if claims == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	userID, err := primitive.ObjectIDFromHex(c.Param("user_id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user_id"})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := h.authRepo.ActivateUser(ctx, userID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	h.auditLogger.LogAsync(audit.Entry{
		Action:     audit.ActionUserActivated,
		ActorID:    claims.UserID,
		OrgID:      c.Param("org_id"),
		TargetID:   userID.Hex(),
		TargetType: "user",
		IPAddress:  c.ClientIP(),
	})

	c.JSON(http.StatusOK, gin.H{"message": "user activated"})
}

// DeactivateUser handles DELETE /api/orgs/:org_id/users/:user_id.
// Prevents a user from logging in without permanently deleting their account.
func (h *UserHandler) DeactivateUser(c *gin.Context) {
	claims := claimsFromContext(c)
	if claims == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	userID, err := primitive.ObjectIDFromHex(c.Param("user_id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user_id"})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := h.authRepo.DeactivateUser(ctx, userID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	h.auditLogger.LogAsync(audit.Entry{
		Action:     audit.ActionUserDeactivated,
		ActorID:    claims.UserID,
		OrgID:      c.Param("org_id"),
		TargetID:   userID.Hex(),
		TargetType: "user",
		IPAddress:  c.ClientIP(),
	})

	c.JSON(http.StatusOK, gin.H{"message": "user deactivated"})
}

// DeleteUser handles DELETE /api/orgs/:org_id/users/:user_id/permanent.
// Permanently removes a user document from the database.
func (h *UserHandler) DeleteUser(c *gin.Context) {
	claims := claimsFromContext(c)
	if claims == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	userID, err := primitive.ObjectIDFromHex(c.Param("user_id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user_id"})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := h.authRepo.DeleteUser(ctx, userID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	h.auditLogger.LogAsync(audit.Entry{
		Action:     audit.ActionUserDeleted,
		ActorID:    claims.UserID,
		OrgID:      c.Param("org_id"),
		TargetID:   userID.Hex(),
		TargetType: "user",
		IPAddress:  c.ClientIP(),
	})

	c.JSON(http.StatusOK, gin.H{"message": "user deleted"})
}

// UpdateMe handles PATCH /api/users/me.
// Allows the authenticated user to change their own password.
func (h *UserHandler) UpdateMe(c *gin.Context) {
	claims := claimsFromContext(c)
	if claims == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	var req struct {
		CurrentPassword string `json:"current_password" binding:"required"`
		NewPassword     string `json:"new_password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if len(req.NewPassword) < 8 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "password must be at least 8 characters"})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	userID, err := primitive.ObjectIDFromHex(claims.UserID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user_id in token"})
		return
	}

	user, err := h.authRepo.FindByID(ctx, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
		return
	}

	if !h.authRepo.VerifyPassword(user, req.CurrentPassword) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "current password is incorrect"})
		return
	}

	if err := h.authRepo.UpdatePassword(ctx, userID, req.NewPassword); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	h.auditLogger.LogAsync(audit.Entry{
		Action:     audit.ActionPasswordChanged,
		ActorID:    claims.UserID,
		OrgID:      claims.OrgID,
		TargetID:   claims.UserID,
		TargetType: "user",
		IPAddress:  c.ClientIP(),
	})

	c.JSON(http.StatusOK, gin.H{"message": "password updated"})
}