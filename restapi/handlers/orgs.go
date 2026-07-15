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
	"sage/internal/database"
	"sage/internal/models"
)

// OrgHandler handles endpoints for managing organizations, teams, and memberships.
type OrgHandler struct {
	orgRepo     *database.OrgRepository
	authRepo    *auth.Repository
	auditLogger *audit.Logger
}

// NewOrgHandler creates an OrgHandler wired to the given dependencies.
func NewOrgHandler(orgRepo *database.OrgRepository, authRepo *auth.Repository, auditLogger *audit.Logger) *OrgHandler {
	return &OrgHandler{orgRepo: orgRepo, authRepo: authRepo, auditLogger: auditLogger}
}

// ListOrgs handles GET /api/admin/orgs.
// Returns all organizations. Super admin only.
func (h *OrgHandler) ListOrgs(c *gin.Context) {
	claims := claimsFromContext(c)
	if claims == nil || !claims.IsSuperAdmin {
		c.JSON(http.StatusForbidden, gin.H{"error": "super admin required"})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	orgs, err := h.orgRepo.ListOrgs(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, orgs)
}

// CreateOrg handles POST /api/admin/orgs.
// Creates a new organization. Super admin only.
func (h *OrgHandler) CreateOrg(c *gin.Context) {
	claims := claimsFromContext(c)
	if claims == nil || !claims.IsSuperAdmin {
		c.JSON(http.StatusForbidden, gin.H{"error": "super admin required"})
		return
	}

	var req struct {
		Name   string `json:"name" binding:"required"`
		Domain string `json:"domain" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	org, err := h.orgRepo.CreateOrg(ctx, req.Name, req.Domain)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	h.auditLogger.LogAsync(audit.Entry{
		Action:     audit.ActionOrgCreated,
		ActorID:    claims.UserID,
		OrgID:      org.ID.Hex(),
		TargetID:   org.ID.Hex(),
		TargetType: "organization",
		IPAddress:  c.ClientIP(),
	})

	c.JSON(http.StatusCreated, org)
}

// DeleteOrg handles DELETE /api/admin/orgs/:org_id.
// Permanently removes an organization. Super admin only.
func (h *OrgHandler) DeleteOrg(c *gin.Context) {
	claims := claimsFromContext(c)
	if claims == nil || !claims.IsSuperAdmin {
		c.JSON(http.StatusForbidden, gin.H{"error": "super admin required"})
		return
	}

	orgID, err := primitive.ObjectIDFromHex(c.Param("org_id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid org_id"})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := h.orgRepo.DeleteOrg(ctx, orgID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	h.auditLogger.LogAsync(audit.Entry{
		Action:     audit.ActionOrgDeleted,
		ActorID:    claims.UserID,
		TargetID:   orgID.Hex(),
		TargetType: "organization",
		IPAddress:  c.ClientIP(),
	})

	c.JSON(http.StatusOK, gin.H{"message": "organization deleted"})
}

// GetOrg handles GET /api/admin/orgs/:org_id.
// Returns a single organization by ID.
func (h *OrgHandler) GetOrg(c *gin.Context) {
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

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	org, err := h.orgRepo.GetOrgByID(ctx, orgID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "organization not found"})
		return
	}

	c.JSON(http.StatusOK, org)
}

// ListTeams handles GET /api/orgs/:org_id/teams.
// Returns all teams within the organization.
func (h *OrgHandler) ListTeams(c *gin.Context) {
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

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	teams, err := h.orgRepo.GetTeamsByOrg(ctx, orgID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, teams)
}

// CreateTeam handles POST /api/orgs/:org_id/teams.
// Creates a new team within the organization.
func (h *OrgHandler) CreateTeam(c *gin.Context) {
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

	var req struct {
		Name        string `json:"name" binding:"required"`
		Description string `json:"description"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	team, err := h.orgRepo.CreateTeam(ctx, orgID, req.Name, req.Description)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	h.auditLogger.LogAsync(audit.Entry{
		Action:     audit.ActionTeamCreated,
		ActorID:    claims.UserID,
		OrgID:      orgID.Hex(),
		TargetID:   team.ID.Hex(),
		TargetType: "team",
		IPAddress:  c.ClientIP(),
	})

	c.JSON(http.StatusCreated, team)
}

// DeleteTeam handles DELETE /api/orgs/:org_id/teams/:team_id.
// Removes a team from the organization.
func (h *OrgHandler) DeleteTeam(c *gin.Context) {
	claims := claimsFromContext(c)
	if claims == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	teamID, err := primitive.ObjectIDFromHex(c.Param("team_id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid team_id"})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := h.orgRepo.DeleteTeam(ctx, teamID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	h.auditLogger.LogAsync(audit.Entry{
		Action:     audit.ActionTeamDeleted,
		ActorID:    claims.UserID,
		OrgID:      c.Param("org_id"),
		TargetID:   teamID.Hex(),
		TargetType: "team",
		IPAddress:  c.ClientIP(),
	})

	c.JSON(http.StatusOK, gin.H{"message": "team deleted"})
}

// ListUsers handles GET /api/orgs/:org_id/users.
// Returns all users within the organization.
func (h *OrgHandler) ListUsers(c *gin.Context) {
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

	users, err := h.authRepo.ListUsersByOrg(ctx, orgID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	type userResponse struct {
		ID           string   `json:"id"`
		Username     string   `json:"username"`
		Email        string   `json:"email"`
		IsActive     bool     `json:"is_active"`
		IsSuperAdmin bool     `json:"is_super_admin"`
		Roles        []string `json:"roles"`
	}

	var resp []userResponse
	for _, u := range users {
		roles, _ := h.authRepo.GetRolesForUser(ctx, u.ID)
		resp = append(resp, userResponse{
			ID:           u.ID.Hex(),
			Username:     u.Username,
			Email:        u.Email,
			IsActive:     u.IsActive,
			IsSuperAdmin: u.IsSuperAdmin,
			Roles:        roles,
		})
	}

	c.JSON(http.StatusOK, resp)
}

// CreateUser handles POST /api/orgs/:org_id/users.
// Creates a new user within the organization and optionally assigns them
// to a team.
func (h *OrgHandler) CreateUser(c *gin.Context) {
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
		Username string `json:"username" binding:"required"`
		Email    string `json:"email" binding:"required"`
		Password string `json:"password" binding:"required"`
		TeamID   string `json:"team_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	user, err := h.authRepo.CreateUser(ctx, orgID, req.Username, req.Email, req.Password, false)
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		return
	}

	// If a team was specified, add the new user as a team_user member.
	if req.TeamID != "" {
		teamID, err := primitive.ObjectIDFromHex(req.TeamID)
		if err == nil {
			_, _ = h.authRepo.AddMembership(ctx, user.ID, orgID, &teamID, models.RoleTeamUser)
		}
	}

	h.auditLogger.LogAsync(audit.Entry{
		Action:     audit.ActionUserCreated,
		ActorID:    claims.UserID,
		OrgID:      orgID.Hex(),
		TargetID:   user.ID.Hex(),
		TargetType: "user",
		IPAddress:  c.ClientIP(),
	})

	c.JSON(http.StatusCreated, gin.H{
		"id":       user.ID.Hex(),
		"username": user.Username,
		"email":    user.Email,
	})
}

// AddMember handles POST /api/orgs/:org_id/teams/:team_id/members.
// Adds an existing user to a team with the specified role.
func (h *OrgHandler) AddMember(c *gin.Context) {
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

	teamID, err := primitive.ObjectIDFromHex(c.Param("team_id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid team_id"})
		return
	}

	if !claims.IsSuperAdmin && claims.OrgID != orgID.Hex() {
		c.JSON(http.StatusForbidden, gin.H{"error": "access denied"})
		return
	}

	var req struct {
		UserID string      `json:"user_id" binding:"required"`
		Role   models.Role `json:"role" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	switch req.Role {
	case models.RoleOrgAdmin, models.RoleTeamAdmin, models.RoleTeamUser:
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid role"})
		return
	}

	userID, err := primitive.ObjectIDFromHex(req.UserID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user_id"})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	membership, err := h.authRepo.AddMembership(ctx, userID, orgID, &teamID, req.Role)
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		return
	}

	h.auditLogger.LogAsync(audit.Entry{
		Action:     audit.ActionMemberAdded,
		ActorID:    claims.UserID,
		OrgID:      orgID.Hex(),
		TargetID:   req.UserID,
		TargetType: "user",
		IPAddress:  c.ClientIP(),
		Details:    map[string]interface{}{"team_id": teamID.Hex(), "role": req.Role},
	})

	c.JSON(http.StatusCreated, membership)
}

// RemoveMember handles DELETE /api/orgs/:org_id/teams/:team_id/members/:user_id.
// Removes a user from a team.
func (h *OrgHandler) RemoveMember(c *gin.Context) {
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

	teamID, err := primitive.ObjectIDFromHex(c.Param("team_id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid team_id"})
		return
	}

	userID, err := primitive.ObjectIDFromHex(c.Param("user_id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user_id"})
		return
	}

	if !claims.IsSuperAdmin && claims.OrgID != orgID.Hex() {
		c.JSON(http.StatusForbidden, gin.H{"error": "access denied"})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := h.authRepo.RemoveMembership(ctx, userID, orgID, &teamID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	h.auditLogger.LogAsync(audit.Entry{
		Action:     audit.ActionMemberRemoved,
		ActorID:    claims.UserID,
		OrgID:      orgID.Hex(),
		TargetID:   userID.Hex(),
		TargetType: "user",
		IPAddress:  c.ClientIP(),
		Details:    map[string]interface{}{"team_id": teamID.Hex()},
	})

	c.JSON(http.StatusOK, gin.H{"message": "member removed"})
}

// GetTeamMembers handles GET /api/orgs/:org_id/teams/:team_id/members.
// Returns all users who are members of the specified team.
func (h *OrgHandler) GetTeamMembers(c *gin.Context) {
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

	teamID, err := primitive.ObjectIDFromHex(c.Param("team_id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid team_id"})
		return
	}

	if !claims.IsSuperAdmin && claims.OrgID != orgID.Hex() {
		c.JSON(http.StatusForbidden, gin.H{"error": "access denied"})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	users, err := h.orgRepo.GetTeamMembers(ctx, orgID, teamID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, users)
}