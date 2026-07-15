// Package auth provides JWT generation and verification, password hashing,
// token revocation via Redis, and the Gin authentication middleware.
package auth

import (
	"errors"
	"time"

	"sage/internal/models"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// JWTManager handles signing and verifying JSON Web Tokens.
type JWTManager struct {
	secretKey     string
	tokenDuration time.Duration
}

// jwtClaims extends the standard JWT registered claims with Sage-specific
// identity and authorization fields.
type jwtClaims struct {
	jwt.RegisteredClaims
	UserID       string   `json:"user_id"`
	Username     string   `json:"username"`
	Email        string   `json:"email"`
	OrgID        string   `json:"org_id"`
	IsSuperAdmin bool     `json:"is_super_admin"`
	Roles        []string `json:"roles"`
}

// NewJWTManager creates a JWTManager that signs tokens with secretKey and
// issues them with the given duration until expiry.
func NewJWTManager(secretKey string, tokenDuration time.Duration) *JWTManager {
	return &JWTManager{secretKey: secretKey, tokenDuration: tokenDuration}
}

// Generate creates and signs a JWT for the given user and role set.
// Super admin tokens carry "super_admin" as the OrgID rather than an ObjectID.
func (m *JWTManager) Generate(user *models.User, roles []string) (string, time.Time, error) {
	expiresAt := time.Now().Add(m.tokenDuration)
	tokenID := uuid.New().String()

	claims := jwtClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        tokenID,
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Subject:   user.ID.Hex(),
		},
		UserID:   user.ID.Hex(),
		Username: user.Username,
		Email:    user.Email,
		OrgID: func() string {
			if user.IsSuperAdmin {
				return "super_admin"
			}
			return user.OrgID.Hex()
		}(),
		IsSuperAdmin: user.IsSuperAdmin,
		Roles:        roles,
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(m.secretKey))
	if err != nil {
		return "", time.Time{}, err
	}

	return signed, expiresAt, nil
}

// Verify parses and validates a signed JWT string, returning the extracted
// claims on success or an error if the token is invalid or expired.
func (m *JWTManager) Verify(tokenStr string) (*models.Claims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &jwtClaims{}, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(m.secretKey), nil
	})
	if err != nil {
		return nil, err
	}

	claims, ok := token.Claims.(*jwtClaims)
	if !ok || !token.Valid {
		return nil, errors.New("invalid token")
	}

	return &models.Claims{
		TokenID:      claims.ID,
		UserID:       claims.UserID,
		Username:     claims.Username,
		Email:        claims.Email,
		OrgID:        claims.OrgID,
		IsSuperAdmin: claims.IsSuperAdmin,
		Roles:        claims.Roles,
		ExpiresAt:    claims.ExpiresAt.Time,
	}, nil
}

// GenerateGuest issues a short-lived read-only JWT for unauthenticated users.
// Guest tokens carry a "guest" role and no user or org identity, expiring
// after one hour.
func (m *JWTManager) GenerateGuest() (string, time.Time, error) {
	expiresAt := time.Now().Add(1 * time.Hour)
	tokenID := uuid.New().String()

	claims := jwtClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        tokenID,
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Subject:   "guest",
		},
		UserID:       "",
		Username:     "guest",
		Email:        "",
		OrgID:        "",
		IsSuperAdmin: false,
		Roles:        []string{"guest"},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(m.secretKey))
	if err != nil {
		return "", time.Time{}, err
	}

	return signed, expiresAt, nil
}