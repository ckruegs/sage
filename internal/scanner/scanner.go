// Package scanner provides TLS certificate scanning functionality.
// It supports single-host scans with progress reporting and cancellation,
// as well as concurrent range scans across multiple targets.
package scanner

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"strings"
	"time"

	log "github.com/sirupsen/logrus"
	"go.mongodb.org/mongo-driver/bson/primitive"
	mongodriver "go.mongodb.org/mongo-driver/mongo"

	"sage/internal/config"
	"sage/internal/database"
	"sage/internal/metrics"
	"sage/internal/models"
	"sage/proto"
)

// Scanner handles TLS certificate scanning and storage.
type Scanner struct {
	db     *mongodriver.Client
	cfg    *config.Config
	dialer *net.Dialer
}

// NewScanner creates a new Scanner with a 10-second dial timeout.
func NewScanner(db *mongodriver.Client, cfg *config.Config) *Scanner {
	return &Scanner{
		db:  db,
		cfg: cfg,
		dialer: &net.Dialer{
			Timeout: 10 * time.Second,
		},
	}
}

// ProgressFunc is called with a stage label and a 0-100 progress value as a
// scan moves through its steps. Implementations should return quickly.
type ProgressFunc func(stage string, progress int)

// ScanHost dials hostname:443 (or the port specified in hostname) and performs
// a TLS handshake, returning all certificates in the peer's chain.
// The provided ctx governs both the TCP dial and the TLS handshake, so
// cancelling ctx aborts an in-flight connection attempt.
func (s *Scanner) ScanHost(ctx context.Context, host string) ([]*proto.Certificate, error) {
	if !strings.Contains(host, ":") {
		host = host + ":443"
	}

	conn, err := s.dialer.DialContext(ctx, "tcp", host)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to %s: %w", host, err)
	}
	defer conn.Close()

	tlsConfig := &tls.Config{
		InsecureSkipVerify: true,
		ServerName:         hostOnly(host),
	}

	tlsConn := tls.Client(conn, tlsConfig)
	defer tlsConn.Close()

	if err := tlsConn.HandshakeContext(ctx); err != nil {
		return nil, fmt.Errorf("TLS handshake failed for %s: %w", host, err)
	}

	var certs []*proto.Certificate
	for _, cert := range tlsConn.ConnectionState().PeerCertificates {
		certs = append(certs, convertCert(cert))
	}

	return certs, nil
}

// hostOnly strips the port from a host:port string for use as the TLS SNI value.
func hostOnly(hostport string) string {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		return hostport
	}
	return host
}

// ScanAndStore scans a hostname and stores the result in MongoDB scoped to
// the given org and team. It is equivalent to calling ScanAndStoreWithProgress
// with a nil progress function.
func (s *Scanner) ScanAndStore(ctx context.Context, hostname string, orgID primitive.ObjectID, teamID *primitive.ObjectID, ownerID *primitive.ObjectID, ownerTeamID *primitive.ObjectID, ownerUsername string, ownerEmail string, ownerTeamName string) error {
	return s.ScanAndStoreWithProgress(ctx, hostname, orgID, teamID, ownerID, ownerTeamID, ownerUsername, ownerEmail, ownerTeamName, nil)
}

// ScanAndStoreWithProgress scans a hostname and stores the result in MongoDB,
// calling report after each major stage: resolving (5%), connecting (30%),
// storing (75%), done (100%). report may be nil.
//
// If ctx is cancelled, the scan is aborted as soon as possible — DNS lookups
// and TLS connections both honour ctx — and a context error is returned.
func (s *Scanner) ScanAndStoreWithProgress(ctx context.Context, hostname string, orgID primitive.ObjectID, teamID *primitive.ObjectID, ownerID *primitive.ObjectID, ownerTeamID *primitive.ObjectID, ownerUsername string, ownerEmail string, ownerTeamName string, report ProgressFunc) error {
	if report == nil {
		report = func(string, int) {}
	}

	start := time.Now()

	report("resolving", 5)

	resolver := net.DefaultResolver
	ips, err := resolver.LookupHost(ctx, hostname)
	if err != nil {
		metrics.ScansTotal.WithLabelValues(orgID.Hex(), "failed").Inc()
		return fmt.Errorf("DNS lookup failed for %s: %w", hostname, err)
	}

	report("connecting", 30)

	protoCerts, err := s.ScanHost(ctx, hostname)
	if err != nil {
		metrics.ScansTotal.WithLabelValues(orgID.Hex(), "failed").Inc()
		return err
	}

	report("storing", 75)

	certs := convertToModelCerts(protoCerts)

	for _, ip := range ips {
		if err := database.UpsertCertificate(ctx, s.db, s.cfg.MongoDB, s.cfg.MongoCollection, orgID, teamID, hostname, ip, certs, ownerID, ownerTeamID, ownerUsername, ownerEmail, ownerTeamName); err != nil {
			log.WithError(err).WithField("hostname", hostname).Error("Failed to upsert certificate")
		}
	}

	metrics.ScansTotal.WithLabelValues(orgID.Hex(), "success").Inc()
	metrics.ScanDuration.Observe(time.Since(start).Seconds())

	log.WithFields(log.Fields{
		"hostname": hostname,
		"ips":      ips,
		"certs":    len(certs),
		"org_id":   orgID.Hex(),
	}).Info("Scan complete")

	report("done", 100)

	return nil
}

// ScanRange scans all hostnames concurrently using up to concurrency goroutines,
// scoped to the given org and team. Ownership fields are not set for range scans —
// certs are left unclaimed for team members to assign.
func (s *Scanner) ScanRange(ctx context.Context, hostnames []string, concurrency int, orgID primitive.ObjectID, teamID *primitive.ObjectID) {
	if concurrency <= 0 {
		concurrency = 5
	}

	sem := make(chan struct{}, concurrency)
	for _, h := range hostnames {
		sem <- struct{}{}
		go func(hostname string) {
			defer func() { <-sem }()
			if err := s.ScanAndStore(ctx, hostname, orgID, teamID, nil, nil, "", "", ""); err != nil {
				log.WithError(err).WithField("hostname", hostname).Warn("Scan failed")
			}
		}(h)
	}

	// Drain the semaphore to wait for all goroutines to finish.
	for i := 0; i < concurrency; i++ {
		sem <- struct{}{}
	}
}

// convertCert converts an x509.Certificate to the protobuf Certificate type
// used internally for transport between the scanner and storage layers.
func convertCert(cert *x509.Certificate) *proto.Certificate {
	var sans []string
	sans = append(sans, cert.DNSNames...)
	for _, ip := range cert.IPAddresses {
		sans = append(sans, ip.String())
	}

	return &proto.Certificate{
		Subject:            cert.Subject.CommonName,
		Issuer:             cert.Issuer.CommonName,
		NotBefore:          cert.NotBefore.Unix(),
		NotAfter:           cert.NotAfter.Unix(),
		SerialNumber:       cert.SerialNumber.String(),
		SubjectAltNames:    sans,
		IsExpired:          time.Now().After(cert.NotAfter),
		DaysUntilExpiry:    int32(time.Until(cert.NotAfter).Hours() / 24),
		SignatureAlgorithm: cert.SignatureAlgorithm.String(),
	}
}

// convertToModelCerts converts a slice of proto certificates to the MongoDB
// model format used for persistence.
func convertToModelCerts(protoCerts []*proto.Certificate) []models.Certificate {
	certs := make([]models.Certificate, 0, len(protoCerts))
	for _, p := range protoCerts {
		certs = append(certs, models.Certificate{
			Subject:            p.Subject,
			Issuer:             p.Issuer,
			NotBefore:          p.NotBefore,
			NotAfter:           p.NotAfter,
			SerialNumber:       p.SerialNumber,
			SignatureAlgorithm: p.SignatureAlgorithm,
			IsCA:               false,
			DNSNames:           p.SubjectAltNames,
		})
	}
	return certs
}