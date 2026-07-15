package restapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	log "github.com/sirupsen/logrus"
	"go.mongodb.org/mongo-driver/bson/primitive"
	mongodriver "go.mongodb.org/mongo-driver/mongo"

	"sage/internal/audit"
	"sage/internal/auth"
	"sage/internal/cache"
	"sage/internal/config"
	"sage/internal/database"
	"sage/internal/jobs"
	"sage/internal/metrics"
	"sage/internal/middleware"
	"sage/internal/models"
	"sage/internal/scanner"
	"sage/internal/scheduler"
	"sage/restapi/handlers"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		matched, _ := regexp.MatchString(`^https?://localhost(:\d+)?$`, origin)
		return matched
	},
}

type wsClient struct {
	conn *websocket.Conn
	send chan []byte
}

type Server struct {
	db            *mongodriver.Client
	cache         *cache.Client
	cfg           *config.Config
	jwtManager    *auth.JWTManager
	authRepo      *auth.Repository
	orgRepo       *database.OrgRepository
	schedRepo     *database.ScheduleRepository
	exclusionRepo *database.ExclusionRepository
	sched         *scheduler.Scheduler
	auditLogger   *audit.Logger
	revoker       *auth.TokenRevoker
	router        *gin.Engine
	scanner       *scanner.Scanner
	jobManager    *jobs.Manager
	wsClients     map[*wsClient]bool
	wsMu          sync.Mutex
}

func NewServer(db *mongodriver.Client, cache *cache.Client, cfg *config.Config, jwtManager *auth.JWTManager, authRepo *auth.Repository, orgRepo *database.OrgRepository, schedRepo *database.ScheduleRepository, exclusionRepo *database.ExclusionRepository, sched *scheduler.Scheduler, auditLogger *audit.Logger, revoker *auth.TokenRevoker) *Server {
	if cfg.Environment == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	s := &Server{
		db:            db,
		cache:         cache,
		cfg:           cfg,
		jwtManager:    jwtManager,
		authRepo:      authRepo,
		orgRepo:       orgRepo,
		schedRepo:     schedRepo,
		exclusionRepo: exclusionRepo,
		sched:         sched,
		auditLogger:   auditLogger,
		revoker:       revoker,
		router:        gin.New(),
		scanner:       scanner.NewScanner(db, cfg),
		wsClients:     make(map[*wsClient]bool),
	}

	s.jobManager = jobs.NewManager()
	s.jobManager.SetBroadcastFunc(s.broadcastJobUpdate)
	s.setupMiddleware()
	s.setupRoutes()
	return s
}

func (s *Server) setupMiddleware() {
	s.router.Use(gin.Recovery())

	rateLimiter := middleware.NewRateLimiter(10, 30)
	s.router.Use(rateLimiter.Middleware())

	s.router.Use(func(c *gin.Context) {
		start := time.Now()
		path := c.FullPath()
		if path == "" {
			path = c.Request.URL.Path
		}

		c.Next()

		duration := time.Since(start).Seconds()
		status := strconv.Itoa(c.Writer.Status())

		metrics.HTTPRequestsTotal.WithLabelValues(
			c.Request.Method,
			path,
			status,
		).Inc()

		metrics.HTTPRequestDuration.WithLabelValues(
			c.Request.Method,
			path,
		).Observe(duration)

		log.WithFields(log.Fields{
			"method":  c.Request.Method,
			"path":    path,
			"status":  c.Writer.Status(),
			"latency": time.Since(start),
		}).Info("HTTP request")
	})

	s.router.Use(func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "http://localhost:3000")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Authorization,Content-Type")
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	})
}

func (s *Server) setupRoutes() {
	authHandler := handlers.NewAuthHandler(s.authRepo, s.jwtManager, s.auditLogger, s.revoker)
	orgHandler := handlers.NewOrgHandler(s.orgRepo, s.authRepo, s.auditLogger)
	userHandler := handlers.NewUserHandler(s.authRepo, s.auditLogger)
	scheduleHandler := handlers.NewScheduleHandler(s.schedRepo, s.auditLogger, s.sched)

	s.router.GET("/health", s.handleHealth)
	s.router.GET("/metrics", gin.WrapH(promhttp.Handler()))

	authGroup := s.router.Group("/auth")
	{
		authGroup.POST("/login", authHandler.Login)
		authGroup.POST("/logout", auth.Middleware(s.jwtManager, s.revoker), authHandler.Logout)
		authGroup.GET("/me", auth.Middleware(s.jwtManager), authHandler.Me)
	}

	s.router.GET("/api/hosts", s.handleGetHosts)
	s.router.GET("/api/stats", s.handleGetStats)

	api := s.router.Group("/api", auth.Middleware(s.jwtManager, s.revoker))
	{
		// Certificate routes - Read routes
		// api.GET("/hosts", s.handleGetHosts)
		api.GET("/hosts/:hostname", s.handleGetHost)
		// api.GET("/stats", s.handleGetStats)

		// Certificate routes - Write routes
		api.POST("/scan", s.handleScanHost)
		api.POST("/scan/range", s.handleScanRange)
		api.POST("/hosts/:hostname/claim", s.handleClaimCertificate)
		api.POST("/hosts/:hostname/assign", s.handleAssignCertificate)
		api.DELETE("/hosts/:hostname/claim", s.handleUnclaimCertificate)
		api.PATCH("/users/me", s.handleUpdateMe)
		api.DELETE("/scan-jobs/:job_id", s.handleCancelScanJob)
		api.DELETE("/hosts/:hostname", s.handleDeleteHost)

		// Super Admin only
		superAdmin := api.Group("/admin", auth.RequireRole(auth.RoleOrgAdmin))
		{
			superAdmin.POST("/orgs", orgHandler.CreateOrg)
			superAdmin.GET("/orgs", orgHandler.ListOrgs)
			superAdmin.GET("/orgs/:org_id", orgHandler.GetOrg)
			superAdmin.DELETE("/orgs/:org_id", orgHandler.DeleteOrg)
			superAdmin.GET("/users", s.handleListUsers)
		}

		// Org - User - Reads
		orgsRead := api.Group("/orgs")
		{
			orgsRead.GET("/:org_id/teams", orgHandler.ListTeams)
			orgsRead.GET("/:org_id/teams/:team_id/members", orgHandler.GetTeamMembers)
		}

		// Org - Admin - Writes
		orgs := api.Group("/orgs", auth.RequireRole(auth.RoleOrgAdmin))
		{
			orgs.POST("/:org_id/teams", orgHandler.CreateTeam)
			orgs.POST("/:org_id/users", orgHandler.CreateUser)
			orgs.GET("/:org_id/users", orgHandler.ListUsers)
			orgs.DELETE("/:org_id/users/:user_id", userHandler.DeactivateUser)
			orgs.PATCH("/:org_id/users/:user_id/activate", userHandler.ActivateUser)
			orgs.DELETE("/:org_id/users/:user_id/permanent", userHandler.DeleteUser)
			orgs.POST("/:org_id/teams/:team_id/members", orgHandler.AddMember)
			orgs.DELETE("/:org_id/teams/:team_id/members/:user_id", orgHandler.RemoveMember)
		}

		// Schedule - User - Reads
		schedulesRead := api.Group("/orgs/:org_id/schedules")
		{
			schedulesRead.GET("", scheduleHandler.ListSchedules)
			schedulesRead.GET("/:schedule_id", scheduleHandler.GetSchedule)
			schedulesRead.GET("/:schedule_id/runs", scheduleHandler.ListScanRuns)
		}

		// Schedule - Admin - Writes
		schedules := api.Group("/orgs/:org_id/schedules", auth.RequireRole(auth.RoleTeamAdmin))
		{
			schedules.POST("", scheduleHandler.CreateSchedule)
			schedules.PUT("/:schedule_id/toggle", scheduleHandler.ToggleSchedule)
			schedules.POST("/:schedule_id/run", scheduleHandler.RunNow)
			schedules.DELETE("/:schedule_id", scheduleHandler.DeleteSchedule)
		}

		// Alert - User - Reads
		alertsRead := api.Group("/orgs/:org_id/alerts")
		{
			alertsRead.GET("/channels", scheduleHandler.ListAlertChannels)
		}

		// Alert - Admin - Writes
		alerts := api.Group("/orgs/:org_id/alerts", auth.RequireRole(auth.RoleTeamAdmin))
		{
			alerts.POST("/channels", scheduleHandler.CreateAlertChannel)
			alerts.DELETE("/channels/:channel_id", scheduleHandler.DeleteAlertChannel)
		}

		// Exclusion - User - Reads
		exclusionHandler := handlers.NewExclusionHandler(s.exclusionRepo, s.auditLogger)
		exclusionsRead := api.Group("/orgs/:org_id/exclusions")
		{
			exclusionsRead.GET("", exclusionHandler.ListExclusions)
		}

		// Exclusion - Admin - Writes
		exclusions := api.Group("/orgs/:org_id/exclusions", auth.RequireRole(auth.RoleTeamAdmin))
		{
			exclusions.POST("", exclusionHandler.CreateExclusion)
			exclusions.DELETE("/:exclusion_id", exclusionHandler.DeleteExclusion)
		}

		// Platform config (super admin only)
		superAdmin.GET("/config", scheduleHandler.GetPlatformConfig)
		superAdmin.PUT("/config", scheduleHandler.UpsertPlatformConfig)
	}
	s.router.GET("/ws", s.handleWebSocket)
}

func (s *Server) Start() error {
	return s.router.Run(fmt.Sprintf(":%d", s.cfg.RESTAPIPort))
}

// claimsFromContext extracts JWT claims set by the auth middleware.
func claimsFromContext(c *gin.Context) *models.Claims {
	val, exists := c.Get("claims")
	if !exists {
		return nil
	}
	claims, ok := val.(*models.Claims)
	if !ok {
		return nil
	}
	return claims
}

func teamIDFromQuery(c *gin.Context) *primitive.ObjectID {
	raw := c.Query("team_id")
	if raw == "" {
		return nil
	}
	id, err := primitive.ObjectIDFromHex(raw)
	if err != nil {
		return nil
	}
	return &id
}

func (s *Server) handleHealth(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	health := gin.H{
		"status": "healthy",
		"time":   time.Now().UTC(),
		"services": gin.H{
			"mongodb": "healthy",
			"redis":   "healthy",
		},
	}

	overallHealthy := true

	if err := s.db.Ping(ctx, nil); err != nil {
		health["services"].(gin.H)["mongodb"] = "unhealthy"
		overallHealthy = false
	}

	if err := s.cache.Ping(ctx); err != nil {
		health["services"].(gin.H)["redis"] = "unhealthy"
		overallHealthy = false
	}

	if !overallHealthy {
		health["status"] = "unhealthy"
		c.JSON(http.StatusServiceUnavailable, health)
		return
	}

	c.JSON(http.StatusOK, health)
}

func (s *Server) handleGetHosts(c *gin.Context) {
	claims := claimsFromContext(c)
	if claims == nil {
		claims = &models.Claims{IsSuperAdmin: true}
	}

	// Allows super admin filter by org_id
	if claims.IsSuperAdmin {
		if rawOrg := c.Query("org_id"); rawOrg != "" {
			if orgID, err := primitive.ObjectIDFromHex(rawOrg); err == nil {
				claims = &models.Claims{
					UserID:       claims.UserID,
					OrgID:        orgID.Hex(),
					IsSuperAdmin: false,
				}
			}
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	records, err := database.GetAllCertificates(ctx, s.db, s.cfg.MongoDB, s.cfg.MongoCollection, claims, teamIDFromQuery(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, records)
}

func (s *Server) handleGetHost(c *gin.Context) {
	claims := claimsFromContext(c)
	if claims == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	hostname := c.Param("hostname")
	if hostname == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "hostname required"})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	record, err := database.GetCertificateByHostname(ctx, s.db, s.cfg.MongoDB, s.cfg.MongoCollection, hostname, claims, teamIDFromQuery(c))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "host not found"})
		return
	}
	c.JSON(http.StatusOK, record)
}

func (s *Server) handleGetStats(c *gin.Context) {
	claims := claimsFromContext(c)
	if claims == nil {
		claims = &models.Claims{IsSuperAdmin: true}
	}

	if claims.IsSuperAdmin {
		if rawOrg := c.Query("org_id"); rawOrg != "" {
			if orgID, err := primitive.ObjectIDFromHex(rawOrg); err == nil {
				claims = &models.Claims{
					UserID:       claims.UserID,
					OrgID:        orgID.Hex(),
					IsSuperAdmin: false,
				}
			}
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	stats, err := database.GetStats(ctx, s.db, s.cfg.MongoDB, s.cfg.MongoCollection, claims, teamIDFromQuery(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, stats)
}

type scanHostRequest struct {
	Host   string `json:"host" binding:"required"`
	TeamID string `json:"team_id"`
	OrgID  string `json:"org_id"` // only admin
}

type scanRangeRequest struct {
	Subnet string `json:"subnet" binding:"required"`
	TeamID string `json:"team_id"`
	OrgID  string `json:"org_id"` // only admin
}

func (s *Server) handleScanRange(c *gin.Context) {
	claims := claimsFromContext(c)
	if claims == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	var req scanRangeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var orgID primitive.ObjectID
	if claims.IsSuperAdmin {
		if req.OrgID != "" {
			oid, err := primitive.ObjectIDFromHex(req.OrgID)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "invalid org_id"})
				return
			}
			orgID = oid
		} else {
			orgID = primitive.NilObjectID
		}
	} else {
		var err error
		orgID, err = primitive.ObjectIDFromHex(claims.OrgID)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid organization"})
			return
		}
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

	c.JSON(http.StatusAccepted, gin.H{"message": "range scan started", "subnet": req.Subnet})

	go func() {
		hostnames, err := scanner.ExpandSubnet(req.Subnet)
		if err != nil {
			log.WithError(err).WithField("subnet", req.Subnet).Warn("Failed to expand subnet")
			return
		}
		s.scanner.ScanRange(context.Background(), hostnames, 5, orgID, teamID)
	}()
}

func (s *Server) handleScanHost(c *gin.Context) {
	claims := claimsFromContext(c)
	if claims == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	var req scanHostRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if matched, _ := regexp.MatchString(`^[a-zA-Z0-9.\-_:]+$`, req.Host); !matched {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid host format"})
		return
	}

	var orgID primitive.ObjectID
	if claims.IsSuperAdmin {
		if req.OrgID != "" {
			oid, err := primitive.ObjectIDFromHex(req.OrgID)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "invalid org_id"})
				return
			}
			orgID = oid
		} else {
			orgID = primitive.NilObjectID
		}
	} else {
		var err error
		orgID, err = primitive.ObjectIDFromHex(claims.OrgID)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid organization"})
			return
		}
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

	var ownerID *primitive.ObjectID
	var ownerTeamID *primitive.ObjectID
	var ownerUsername, ownerEmail string
	var ownerTeamName string

	if !claims.IsSuperAdmin {
		uid, err := primitive.ObjectIDFromHex(claims.UserID)
		if err == nil {
			ownerID = &uid
			ownerUsername = claims.Username
			ownerEmail = claims.Email

			ctx2, cancel2 := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel2()

			primaryTeam, err := s.authRepo.GetPrimaryTeam(ctx2, uid)
			if err == nil && primaryTeam.TeamID != nil {
				ownerTeamID = primaryTeam.TeamID
				if teamID == nil {
					teamID = primaryTeam.TeamID
				}
				team, teamErr := s.orgRepo.GetTeam(ctx2, *primaryTeam.TeamID)
				if teamErr == nil {
					ownerTeamName = team.Name
				}
			}
		}
	}

	job, jobCtx := s.jobManager.Create(context.Background(), req.Host)

	go func() {
		err := s.scanner.ScanAndStoreWithProgress(jobCtx, req.Host, orgID, teamID, ownerID, ownerTeamID, ownerUsername, ownerEmail, ownerTeamName, func(stage string, progress int) {
			s.jobManager.Report(job.ID, stage, progress)
		})
		s.jobManager.Complete(job.ID, err)
		if err != nil && jobCtx.Err() == nil {
			log.WithError(err).WithField("host", req.Host).Warn("Background scan failed")
		}
	}()

	c.JSON(http.StatusAccepted, gin.H{"message": "scan started", "host": req.Host, "job_id": job.ID})
}
func (s *Server) handleCancelScanJob(c *gin.Context) {
	claims := claimsFromContext(c)
	if claims == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	jobID := c.Param("job_id")
	if !s.jobManager.Cancel(jobID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "job not found or already finished"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "scan cancelled"})
}

func (s *Server) handleListUsers(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"message": "user list - admin only endpoint"})
}

func (s *Server) handleWebSocket(c *gin.Context) {
	token := c.Query("token")
	if token == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "token required"})
		return
	}

	if _, err := s.jwtManager.Verify(token); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
		return
	}

	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.WithError(err).Error("WebSocket upgrade failed")
		return
	}

	client := &wsClient{conn: conn, send: make(chan []byte, 256)}

	s.wsMu.Lock()
	s.wsClients[client] = true
	s.wsMu.Unlock()

	metrics.WebSocketConnections.Inc()

	go s.wsWriter(client)

	defer func() {
		s.wsMu.Lock()
		delete(s.wsClients, client)
		s.wsMu.Unlock()
		close(client.send)
		conn.Close()
		metrics.WebSocketConnections.Dec()
	}()

	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			break
		}
	}
}

func orgIDFromQuery(c *gin.Context) *primitive.ObjectID {
	raw := c.Query("org_id")
	if raw == "" {
		return nil
	}

	id, err := primitive.ObjectIDFromHex(raw)
	if err != nil {
		return nil
	}

	return &id
}

func (s *Server) handleDeleteHost(c *gin.Context) {
	claims := claimsFromContext(c)
	if claims == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	hostname := c.Param("hostname")
	if hostname == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "hostname required"})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Fetch record to check ownership
	record, err := database.GetCertificateByHostname(ctx, s.db, s.cfg.MongoDB, s.cfg.MongoCollection, hostname, claims, nil)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "host not found"})
		return
	}

	// Fetch user's team memberships to check ownership
	var userTeamIDs []primitive.ObjectID
	if !claims.IsSuperAdmin {
		userID, err := primitive.ObjectIDFromHex(claims.UserID)
		if err == nil {
			memberships, err := s.authRepo.GetMemberships(ctx, userID)
			if err == nil {
				for _, m := range memberships {
					if m.TeamID != nil {
						userTeamIDs = append(userTeamIDs, *m.TeamID)
					}
				}
			}
		}
	}

	if !database.CanModifyCertificate(record, claims, userTeamIDs) {
		c.JSON(http.StatusForbidden, gin.H{"error": "you do not have permissions to delete this certificate"})
		return
	}

	if err := database.DeleteCertificate(ctx, s.db, s.cfg.MongoDB, s.cfg.MongoCollection, hostname, claims); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	s.auditLogger.LogAsync(audit.Entry{
		Action:     "certificate.deleted",
		ActorID:    claims.UserID,
		OrgID:      claims.OrgID,
		TargetID:   hostname,
		TargetType: "certificate",
		IPAddress:  c.ClientIP(),
	})

	c.JSON(http.StatusOK, gin.H{"message": "certificate deleted"})
}

func (s *Server) broadcastJobUpdate(u jobs.Update) {
	data, err := json.Marshal(u)
	if err != nil {
		return
	}

	s.wsMu.Lock()
	defer s.wsMu.Unlock()
	for client := range s.wsClients {
		select {
		case client.send <- data:
		default:
			// client buffer full; drop message rather than block
		}
	}
}

func (s *Server) wsWriter(client *wsClient) {
	for msg := range client.send {
		if err := client.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
			return
		}
	}
}

func (s *Server) handleClaimCertificate(c *gin.Context) {
	claims := claimsFromContext(c)
	if claims == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	hostname := c.Param("hostname")

	var req struct {
		Type   string `json:"type" binding:"required"` // "user" or "team"
		TeamID string `json:"team_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	userID, err := primitive.ObjectIDFromHex(claims.UserID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user"})
		return
	}

	var teamID primitive.ObjectID
	if req.Type == "team" {
		if req.TeamID == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "team_id required for team claim"})
			return
		}
		teamID, err = primitive.ObjectIDFromHex(req.TeamID)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid team_id"})
			return
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var ownerTeamName string
	if req.Type == "team" {
		team, err := s.orgRepo.GetTeam(ctx, teamID)
		if err == nil {
			ownerTeamName = team.Name
		}
	}

	if err := database.ClaimCertificate(ctx, s.db, s.cfg.MongoDB, s.cfg.MongoCollection, hostname, claims, nil, req.Type, userID, teamID, claims.Username, claims.Email, ownerTeamName); err != nil {
		if err.Error() == "certificate not found or already claimed" {
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	s.auditLogger.LogAsync(audit.Entry{
		Action:     "certificate.claimed",
		ActorID:    claims.UserID,
		OrgID:      claims.OrgID,
		TargetID:   hostname,
		TargetType: "certificate",
		IPAddress:  c.ClientIP(),
		Details:    map[string]interface{}{"type": req.Type, "team_id": req.TeamID},
	})

	c.JSON(http.StatusOK, gin.H{"message": "certificate claimed", "hostname": hostname, "type": req.Type})
}

func (s *Server) handleUnclaimCertificate(c *gin.Context) {
	claims := claimsFromContext(c)

	if claims == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	hostname := c.Param("hostname")

	var userTeamIDs []primitive.ObjectID
	if !claims.IsSuperAdmin {
		userID, err := primitive.ObjectIDFromHex(claims.UserID)
		if err == nil {
			memberships, err := s.authRepo.GetMemberships(context.Background(), userID)
			if err == nil {
				for _, m := range memberships {
					if m.TeamID != nil {
						userTeamIDs = append(userTeamIDs, *m.TeamID)
					}
				}
			}
		}
	}

	log.WithFields(log.Fields{
		"user_id":       claims.UserID,
		"user_team_ids": userTeamIDs,
		"hostname":      hostname,
	}).Debug("Unclaim permission check")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := database.UnclaimCertificate(ctx, s.db, s.cfg.MongoDB, s.cfg.MongoCollection, hostname, claims, nil, userTeamIDs); err != nil {
		log.WithError(err).WithField("hostname", hostname).Error("Failed to unclaim certificate")
		if err.Error() == "certificate not found" {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		if err.Error() == "you do not have permission to unclaim this certificate" {
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	s.auditLogger.LogAsync(audit.Entry{
		Action:     "certificate.unclaimed",
		ActorID:    claims.UserID,
		OrgID:      claims.OrgID,
		TargetID:   hostname,
		TargetType: "certificate",
		IPAddress:  c.ClientIP(),
	})

	c.JSON(http.StatusOK, gin.H{"message": "certificate unclaimed", "hostname": hostname})
}

func (s *Server) handleUpdateMe(c *gin.Context) {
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
		c.JSON(http.StatusBadRequest, gin.H{"error": "new password must be at least 8 characters"})
		return
	}

	userID, err := primitive.ObjectIDFromHex(claims.UserID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user"})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	foundUser, err := s.authRepo.FindByID(ctx, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
		return
	}

	if !s.authRepo.VerifyPassword(foundUser, req.CurrentPassword) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "current password is incorrect"})
		return
	}

	if err := s.authRepo.UpdatePassword(ctx, userID, req.NewPassword); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	s.auditLogger.LogAsync(audit.Entry{
		Action:     audit.ActionPasswordChanged,
		ActorID:    claims.UserID,
		OrgID:      claims.OrgID,
		TargetID:   claims.UserID,
		TargetType: "user",
		IPAddress:  c.ClientIP(),
	})

	c.JSON(http.StatusOK, gin.H{"message": "password successfully updated"})
}

func (s *Server) handleAssignCertificate(c *gin.Context) {
	claims := claimsFromContext(c)
	if claims == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	// Only admins may assign
	isAdmin := claims.IsSuperAdmin
	if !isAdmin {
		for _, r := range claims.Roles {
			if r == string(models.RoleOrgAdmin) {
				isAdmin = true
				break
			}
		}
	}

	if !isAdmin {
		c.JSON(http.StatusForbidden, gin.H{"error": "only admins may reassign certificates"})
		return
	}

	hostname := c.Param("hostname")

	var req struct {
		Type   string `json:"type" binding:"required"` // User or Team
		UserID string `json:"user_id"`
		TeamID string `json:"team_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var ownerUserID, ownerTeamID primitive.ObjectID
	var ownerUsername, ownerEmail string

	if req.Type == "user" {
		uid, err := primitive.ObjectIDFromHex(req.UserID)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user_id"})
			return
		}

		ownerUserID = uid
		user, err := s.authRepo.FindByID(ctx, uid)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
			return
		}

		ownerUsername = user.Username
		ownerEmail = user.Email
	} else if req.Type == "team" {
		tid, err := primitive.ObjectIDFromHex(req.TeamID)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid team_id"})
			return
		}

		ownerTeamID = tid
	}

	var ownerTeamName string
	if req.Type == "team" {
		team, err := s.orgRepo.GetTeam(ctx, ownerTeamID)
		if err == nil {
			ownerTeamName = team.Name
		}
	}

	if err := database.AssignCertificate(ctx, s.db, s.cfg.MongoDB, s.cfg.MongoCollection, hostname, claims, nil, req.Type, ownerUserID, ownerUsername, ownerEmail, ownerTeamID, ownerTeamName); err != nil {
		if err.Error() == "certificate not found" {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		s.auditLogger.LogAsync(audit.Entry{
			Action:     "certificate.assigned",
			ActorID:    claims.UserID,
			OrgID:      claims.OrgID,
			TargetID:   hostname,
			TargetType: "certificate",
			Details:    map[string]interface{}{"type": req.Type, "user_id": req.UserID, "team_id": req.TeamID},
			IPAddress:  c.ClientIP(),
		})

		c.JSON(http.StatusOK, gin.H{"message": "certificate assigned", "hostname": hostname, "type": req.Type})
	}
}

// requireNotGuest blocks guest from write endpoints.
func requireNotGuest() gin.HandlerFunc {
	return func(c *gin.Context) {
		claims := claimsFromContext(c)
		if claims != nil && claims.IsGuest() {
			c.JSON(http.StatusForbidden, gin.H{"error": "sign in to perform this action"})
			c.Abort()
			return
		}

		c.Next()
	}
}