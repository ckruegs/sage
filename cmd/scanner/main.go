// Command scanner is the Sage TLS Certificate Monitor server.
// It starts both the REST API and gRPC server and runs the certificate
// scan scheduler in the background.
//
// Configuration is loaded from environment variables — see internal/config
// for the full list of supported variables and their defaults.
package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	log "github.com/sirupsen/logrus"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"sage/internal/alerting"
	"sage/internal/audit"
	"sage/internal/auth"
	"sage/internal/cache"
	"sage/internal/config"
	"sage/internal/database"
	"sage/internal/scanner"
	"sage/internal/scheduler"
	"sage/internal/server"
	"sage/proto"
	"sage/restapi"
)

func main() {
	// Load configuration from environment variables.
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load config: %v\n", err)
		os.Exit(1)
	}

	// Connect to MongoDB.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	db, err := database.NewClient(ctx, cfg.MongoURI)
	if err != nil {
		log.WithError(err).Fatal("Failed to connect to MongoDB")
	}
	log.Info("Connected to MongoDB")

	// Connect to Redis (used for JWT token revocation and rate limiting).
	redisClient, err := cache.NewClient(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	if err != nil {
		log.WithError(err).Fatal("Failed to connect to Redis")
	}
	log.Info("Connected to Redis")

	// Initialize repositories.
	orgRepo := database.NewOrgRepository(db, cfg.MongoDB)
	schedRepo := database.NewScheduleRepository(db, cfg.MongoDB)
	exclusionRepo := database.NewExclusionRepository(db, cfg.MongoDB)
	authRepo := auth.NewRepository(db, cfg.MongoDB)

	// Ensure MongoDB indexes exist for all collections.
	indexCtx, indexCancel := context.WithTimeout(context.Background(), 30 * time.Second)
	defer indexCancel()
	if err := authRepo.EnsureIndexes(indexCtx); err != nil {
		log.WithError(err).Warn("Failed to ensure auth indexes")
	}
	if err := orgRepo.EnsureIndexes(indexCtx); err != nil {
		log.WithError(err).Warn("Failed to ensure org indexes")
	}

	// Initialize JWT manager and token revocation.
	jwtManager := auth.NewJWTManager(cfg.JWTSecret, time.Duration(cfg.JWTExpirationHours) * time.Hour)
	revoker := auth.NewTokenRevoker(redisClient.Client())

	// Initialize audit logger (async, non-blocking).
	auditLogger := audit.NewLogger(db, cfg.MongoDB)

	// Initialize scanner and alerter.
	sc := scanner.NewScanner(db, cfg)
	alerter := alerting.New(schedRepo, authRepo, cfg)

	// Initialize and start the scan scheduler.
	// The scheduler runs due scheduled scans every 30 seconds and performs
	// daily alert evaluation independently of scan activity.
	sched := scheduler.New(schedRepo, exclusionRepo, sc, alerter, db, cfg)
	go sched.Start()

	// Ensure a default super admin account exists on first run.
	adminCtx, adminCancel := context.WithTimeout(context.Background(), 10 * time.Second)
	defer adminCancel()
	if err := ensureDefaultAdmin(adminCtx, authRepo); err != nil {
		log.WithError(err).Warn("Failed to ensure default admin")
	}

	// Start the gRPC server.
	// NOTE: currently using insecure credentials — see DEPLOYMENT.md for
	// TLS hardening steps before production use.
	grpcAddr := fmt.Sprintf(":%d", cfg.GRPCPort)
	grpcListener, err := net.Listen("tcp", grpcAddr)
	if err != nil {
		log.WithError(err).Fatal("Failed to listen on gRPC port")
	}

	grpcServer := grpc.NewServer(grpc.Creds(insecure.NewCredentials()))
	scannerServer := server.NewScannerServer(db, cfg)
	proto.RegisterCertificateScannerServer(grpcServer, scannerServer)

	go func() {
		log.WithField("addr", grpcAddr).Info("gRPC server listening")
		if err := grpcServer.Serve(grpcListener); err != nil {
			log.WithError(err).Error("gRPC server error")
		}
	}()

	// Start the REST API server.
	restServer := restapi.NewServer(
		db,
		redisClient,
		cfg,
		jwtManager,
		authRepo,
		orgRepo,
		schedRepo,
		exclusionRepo,
		sched,
		auditLogger,
		revoker,
	)

	go func() {
		log.WithField("port", cfg.RESTAPIPort).Info("REST API server listening")
		if err := restServer.Start(); err != nil {
			log.WithError(err).Fatal("REST API server failed")
		}
	}()

	// Block until SIGINT or SIGTERM, then shut down gracefully.
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	sig := <-quit
	log.WithField("signal", sig).Info("Shutting down...")
	grpcServer.GracefulStop()
	log.Info("Shutdown complete")
}

// ensureDefaultAdmin creates a default super admin account (admin / changeme123!)
// on first run if no users exist in the database.
// The password should be changed immediately after first login.
func ensureDefaultAdmin(ctx context.Context, repo *auth.Repository) error {
	existing, err := repo.FindByUsername(ctx, "admin")
	if err == nil && existing != nil {
		return nil // admin already exists
	}
	_, err = repo.CreateUser(ctx, primitive.NilObjectID, "admin", "admin@sage.local", "changeme123!", true)
	return err
}