// Package server implements the gRPC CertificateScannerServer interface,
// providing ScanHost and ScanRange RPCs for service-to-service or CLI use.
// The REST API is the primary interface for the web frontend.
package server

import (
	"context"
	"fmt"
	"strings"

	log "github.com/sirupsen/logrus"
	"go.mongodb.org/mongo-driver/bson/primitive"
	mongodriver "go.mongodb.org/mongo-driver/mongo"

	"sage/internal/config"
	"sage/internal/scanner"
	"sage/proto"
)

// ScannerServer implements the gRPC CertificateScannerServer interface.
type ScannerServer struct {
	proto.UnimplementedCertificateScannerServer
	scanner *scanner.Scanner
	db      *mongodriver.Client
	cfg     *config.Config
}

// NewScannerServer creates a ScannerServer backed by the given MongoDB client
// and configuration.
func NewScannerServer(db *mongodriver.Client, cfg *config.Config) *ScannerServer {
	return &ScannerServer{
		scanner: scanner.NewScanner(db, cfg),
		db:      db,
		cfg:     cfg,
	}
}

// ScanHost implements the ScanHost gRPC RPC. It performs a TLS scan of the
// requested host and returns the certificate chain. If no port is specified
// in the host field, port 443 is used.
func (s *ScannerServer) ScanHost(ctx context.Context, req *proto.ScanRequest) (*proto.ScanResponse, error) {
	log.WithField("host", req.Host).Info("gRPC ScanHost called")

	if req.Host == "" {
		return nil, fmt.Errorf("host is required")
	}

	host := req.Host
	if !strings.Contains(host, ":") {
		host = host + ":443"
	}

	certs, err := s.scanner.ScanHost(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("scan failed: %w", err)
	}

	return &proto.ScanResponse{
		Host:         req.Host,
		Certificates: certs,
		Success:      true,
	}, nil
}

// ScanRange implements the ScanRange gRPC RPC. It expands the requested subnet
// and launches a background scan of all hosts. The RPC returns immediately
// with the total host count; results are stored in MongoDB asynchronously.
func (s *ScannerServer) ScanRange(ctx context.Context, req *proto.ScanRangeRequest) (*proto.ScanRangeResponse, error) {
	log.WithField("subnet", req.Subnet).Info("gRPC ScanRange called")

	if req.Subnet == "" {
		return nil, fmt.Errorf("subnet is required")
	}

	hostnames, err := scanner.ExpandSubnet(req.Subnet)
	if err != nil {
		return nil, fmt.Errorf("failed to expand subnet: %w", err)
	}

	// Launch the scan in the background — results are stored directly to MongoDB.
	// Scans initiated via gRPC are unowned (NilObjectID) and unclaimed.
	go s.scanner.ScanRange(context.Background(), hostnames, 5, primitive.NilObjectID, nil)

	return &proto.ScanRangeResponse{
		TotalHosts: int32(len(hostnames)),
		Message:    fmt.Sprintf("Started scanning %d hosts in the background", len(hostnames)),
	}, nil
}