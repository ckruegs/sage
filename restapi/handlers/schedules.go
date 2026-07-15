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
	"sage/internal/scheduler"
)

type ScheduleHandler struct {
	schedRepo   *database.ScheduleRepository
	auditLogger *audit.Logger
	scheduler   *scheduler.Scheduler
}

func NewScheduleHandler(schedRepo *database.ScheduleRepository, auditLogger *audit.Logger, sched *scheduler.Scheduler) *ScheduleHandler {
	return &ScheduleHandler{schedRepo: schedRepo, auditLogger: auditLogger, scheduler: sched}
}

// Schedules

func (h *ScheduleHandler) CreateSchedule(c *gin.Context) {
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
		Name        string                `json:"name" binding:"required"`
		Targets     []string              `json:"targets" binding:"required"`
		Exclusions  []string              `json:"exclusions"`
		Ports       []int                 `json:"ports"`
		Interval    models.ScanInterval   `json:"interval" binding:"required"`
		Mode        models.ScanMode       `json:"mode"`
		Concurrency int                   `json:"concurrency"`
		AlertDays   []int                 `json:"alert_days"`
		Window      models.ScheduleWindow `json:"window"`
		TeamID      string                `json:"team_id"`
		Enabled     bool                  `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Validate interval
	switch req.Interval {
	case models.ScanInterval1h, models.ScanInterval6h, models.ScanInterval12h,
		models.ScanInterval24h, models.ScanInterval168h:
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid interval"})
		return
	}

	// Validate mode
	if req.Mode == "" {
		req.Mode = models.ScanModeNormal
	}

	var teamID *primitive.ObjectID
	if req.TeamID != "" {
		id, err := primitive.ObjectIDFromHex(req.TeamID)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid team_id"})
			return
		}
		teamID = &id
	}

	schedule := &models.ScheduledScan{
		OrgID:       orgID,
		TeamID:      teamID,
		Name:        req.Name,
		Targets:     req.Targets,
		Exclusions:  req.Exclusions,
		Ports:       req.Ports,
		Interval:    req.Interval,
		Mode:        req.Mode,
		Concurrency: req.Concurrency,
		AlertDays:   req.AlertDays,
		Window:      req.Window,
		Enabled:     req.Enabled,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	created, err := h.schedRepo.CreateSchedule(ctx, schedule)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	h.auditLogger.LogAsync(audit.Entry{
		Action:     audit.ActionScanStarted,
		ActorID:    claims.UserID,
		OrgID:      orgID.Hex(),
		TargetID:   created.ID.Hex(),
		TargetType: "schedule",
		IPAddress:  c.ClientIP(),
		Details:    map[string]interface{}{"name": created.Name, "interval": created.Interval},
	})

	c.JSON(http.StatusCreated, created)
}

func (h *ScheduleHandler) ListSchedules(c *gin.Context) {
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

	var teamID *primitive.ObjectID
	if raw := c.Query("team_id"); raw != "" {
		id, err := primitive.ObjectIDFromHex(raw)
		if err == nil {
			teamID = &id
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	schedules, err := h.schedRepo.ListSchedules(ctx, orgID, teamID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, schedules)
}

func (h *ScheduleHandler) GetSchedule(c *gin.Context) {
	claims := claimsFromContext(c)
	if claims == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	scheduleID, err := primitive.ObjectIDFromHex(c.Param("schedule_id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid schedule_id"})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	schedule, err := h.schedRepo.GetSchedule(ctx, scheduleID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "schedule not found"})
		return
	}

	if !claims.IsSuperAdmin && claims.OrgID != schedule.OrgID.Hex() {
		c.JSON(http.StatusForbidden, gin.H{"error": "access denied"})
		return
	}

	c.JSON(http.StatusOK, schedule)
}

func (h *ScheduleHandler) ToggleSchedule(c *gin.Context) {
	claims := claimsFromContext(c)
	if claims == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	scheduleID, err := primitive.ObjectIDFromHex(c.Param("schedule_id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid schedule_id"})
		return
	}

	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	schedule, err := h.schedRepo.GetSchedule(ctx, scheduleID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "schedule not found"})
		return
	}

	if !claims.IsSuperAdmin && claims.OrgID != schedule.OrgID.Hex() {
		c.JSON(http.StatusForbidden, gin.H{"error": "access denied"})
		return
	}

	if err := h.schedRepo.ToggleSchedule(ctx, scheduleID, req.Enabled); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"enabled": req.Enabled})
}

func (h *ScheduleHandler) RunNow(c *gin.Context) {
	claims := claimsFromContext(c)
	if claims == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	scheduleID, err := primitive.ObjectIDFromHex(c.Param("schedule_id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid schedule_id"})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	schedule, err := h.schedRepo.GetSchedule(ctx, scheduleID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "schedule not found"})
		return
	}

	if !claims.IsSuperAdmin && claims.OrgID != schedule.OrgID.Hex() {
		c.JSON(http.StatusForbidden, gin.H{"error": "access denied"})
		return
	}

	go h.scheduler.TriggerNow(schedule)

	h.auditLogger.LogAsync(audit.Entry{
		Action:     audit.ActionScanStarted,
		ActorID:    claims.UserID,
		OrgID:      schedule.OrgID.Hex(),
		TargetID:   scheduleID.Hex(),
		TargetType: "schedule",
		IPAddress:  c.ClientIP(),
		Details:    map[string]interface{}{"triggered_by": "manual"},
	})

	c.JSON(http.StatusAccepted, gin.H{"message": "scan triggered"})
}

func (h *ScheduleHandler) DeleteSchedule(c *gin.Context) {
	claims := claimsFromContext(c)
	if claims == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	scheduleID, err := primitive.ObjectIDFromHex(c.Param("schedule_id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid schedule_id"})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	schedule, err := h.schedRepo.GetSchedule(ctx, scheduleID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "schedule not found"})
		return
	}

	if !claims.IsSuperAdmin && claims.OrgID != schedule.OrgID.Hex() {
		c.JSON(http.StatusForbidden, gin.H{"error": "access denied"})
		return
	}

	if err := h.schedRepo.DeleteSchedule(ctx, scheduleID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "schedule deleted"})
}

func (h *ScheduleHandler) ListScanRuns(c *gin.Context) {
	claims := claimsFromContext(c)
	if claims == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	scheduleID, err := primitive.ObjectIDFromHex(c.Param("schedule_id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid schedule_id"})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	schedule, err := h.schedRepo.GetSchedule(ctx, scheduleID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "schedule not found"})
		return
	}

	if !claims.IsSuperAdmin && claims.OrgID != schedule.OrgID.Hex() {
		c.JSON(http.StatusForbidden, gin.H{"error": "access denied"})
		return
	}

	runs, err := h.schedRepo.ListScanRuns(ctx, scheduleID, 20)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, runs)
}

// Alert channels

func (h *ScheduleHandler) CreateAlertChannel(c *gin.Context) {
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

	var req models.AlertChannel
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	req.OrgID = orgID
	req.Enabled = true

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	created, err := h.schedRepo.CreateAlertChannel(ctx, &req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, created)
}

func (h *ScheduleHandler) ListAlertChannels(c *gin.Context) {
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

	channels, err := h.schedRepo.ListAlertChannels(ctx, orgID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, channels)
}

func (h *ScheduleHandler) DeleteAlertChannel(c *gin.Context) {
	claims := claimsFromContext(c)
	if claims == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	channelID, err := primitive.ObjectIDFromHex(c.Param("channel_id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid channel_id"})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := h.schedRepo.DeleteAlertChannel(ctx, channelID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "alert channel deleted"})
}

// Platform config

func (h *ScheduleHandler) GetPlatformConfig(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cfg, err := h.schedRepo.GetPlatformConfig(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	if cfg == nil {
		c.JSON(http.StatusOK, gin.H{"message": "no platform config set"})
		return
	}

	// Redact password
	cfg.SMTPConfig.Password = ""
	c.JSON(http.StatusOK, cfg)
}

func (h *ScheduleHandler) UpsertPlatformConfig(c *gin.Context) {
	var req models.PlatformConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := h.schedRepo.UpsertPlatformConfig(ctx, &req); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "platform config updated"})
}
