// Package handlers contains Gin HTTP handler implementations for all Sage
// REST API endpoints. Each handler struct is constructed with its required
// repository and service dependencies and registered on the router in
// restapi/restapi.go.
package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"

	"sage/internal/audit"
	"sage/internal/auth"
)

// AuthHandler handles authentication endpoints: login, logout, and me.
type AuthHandler struct {
	repo        *auth.Repository
	jwtManager  *auth.JWTManager
	auditLogger *audit.Logger
	revoker     *auth.TokenRevoker
}

// NewAuthHandler creates an AuthHandler wired to the given dependencies.
func NewAuthHandler(repo *auth.Repository, jwtManager *auth.JWTManager, auditLogger *audit.Logger, revoker *auth.TokenRevoker) *AuthHandler {
	return &AuthHandler{repo: repo, jwtManager: jwtManager, auditLogger: auditLogger, revoker: revoker}
}

// Login handles POST /auth/login. It verifies credentials, issues a JWT,
// and returns user info. Failed attempts are audit-logged with the reason.
func (h *AuthHandler) Login(c *gin.Context) {
	var req auth.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	ip := c.ClientIP()

	user, err := h.repo.FindByUsername(ctx, req.Username)
	if err != nil {
		h.auditLogger.LogAsync(audit.Entry{
			Action:    audit.ActionLoginFailed,
			ActorName: req.Username,
			IPAddress: ip,
			Details:   map[string]interface{}{"reason": "user not found"},
		})
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}

	if !user.IsActive {
		h.auditLogger.LogAsync(audit.Entry{
			Action:    audit.ActionLoginFailed,
			ActorID:   user.ID.Hex(),
			ActorName: user.Username,
			OrgID:     user.OrgID.Hex(),
			IPAddress: ip,
			Details:   map[string]interface{}{"reason": "account disabled"},
		})
		c.JSON(http.StatusUnauthorized, gin.H{"error": "account disabled"})
		return
	}

	if !h.repo.VerifyPassword(user, req.Password) {
		h.auditLogger.LogAsync(audit.Entry{
			Action:    audit.ActionLoginFailed,
			ActorID:   user.ID.Hex(),
			ActorName: user.Username,
			OrgID:     user.OrgID.Hex(),
			IPAddress: ip,
			Details:   map[string]interface{}{"reason": "wrong password"},
		})
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}

	roles, err := h.repo.GetRolesForUser(ctx, user.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load user roles"})
		return
	}

	token, expiresAt, err := h.jwtManager.Generate(user, roles)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate token"})
		return
	}

	h.auditLogger.LogAsync(audit.Entry{
		Action:    audit.ActionLogin,
		ActorID:   user.ID.Hex(),
		ActorName: user.Username,
		OrgID:     user.OrgID.Hex(),
		IPAddress: ip,
	})

	c.JSON(http.StatusOK, auth.LoginResponse{
		Token:     token,
		ExpiresAt: expiresAt,
		User: auth.UserInfo{
			ID:           user.ID.Hex(),
			Username:     user.Username,
			Email:        user.Email,
			OrgID:        user.OrgID.Hex(),
			IsSuperAdmin: user.IsSuperAdmin,
			Roles:        roles,
		},
	})
}

// Logout handles POST /auth/logout. It revokes the caller's JWT via Redis
// so it cannot be reused before its natural expiry.
func (h *AuthHandler) Logout(c *gin.Context) {
	claims, ok := auth.GetClaims(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "not authenticated"})
		return
	}

	if h.revoker != nil && claims.TokenID != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := h.revoker.Revoke(ctx, claims.TokenID, claims.UserID, claims.ExpiresAt); err != nil {
			log.WithError(err).Error("Failed to revoke token")
		}
	}

	h.auditLogger.LogAsync(audit.Entry{
		Action:    audit.ActionLogout,
		ActorID:   claims.UserID,
		OrgID:     claims.OrgID,
		IPAddress: c.ClientIP(),
	})

	c.JSON(http.StatusOK, gin.H{"message": "logged out successfully"})
}

// Me handles GET /auth/me. It returns the identity and role information
// extracted from the caller's JWT without hitting the database.
func (h *AuthHandler) Me(c *gin.Context) {
	claims, ok := auth.GetClaims(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "not authenticated"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":             claims.UserID,
		"user_id":        claims.UserID,
		"username":       claims.Username,
		"email":          claims.Email,
		"org_id":         claims.OrgID,
		"is_super_admin": claims.IsSuperAdmin,
		"roles":          claims.Roles,
	})
}