// Package auth provides JWT generation and verification, password hashing,
// token revocation via Redis, and the Gin authentication middleware.
package auth

import (
	"context"
	"net/http"
	"strings"
	"time"

	"sage/internal/models"

	"github.com/gin-gonic/gin"
)

const claimsKey = "claims"

// Middleware returns a Gin handler that validates the Bearer JWT on every
// request. If a revoker is provided, it also checks whether the token has
// been revoked in Redis. On success the parsed Claims are stored in the Gin
// context under the "claims" key for downstream handlers to retrieve.
func Middleware(jwtManager *JWTManager, revoker ...*TokenRevoker) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authorization header required"})
			return
		}

		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authorization header format must be: Bearer <token>"})
			return
		}

		claims, err := jwtManager.Verify(parts[1])
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired token"})
			return
		}

		// Check revocation if revoker is provided.
		if len(revoker) > 0 && revoker[0] != nil && claims.TokenID != "" {
			ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
			defer cancel()
			revoked, err := revoker[0].IsRevoked(ctx, claims.TokenID)
			if err == nil && revoked {
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "token has been revoked"})
				return
			}
		}

		c.Set(claimsKey, claims)
		c.Next()
	}
}

// RequireRole returns a Gin handler that aborts with 403 unless the caller
// holds the specified role. Super admins bypass all role checks.
func RequireRole(role models.Role) gin.HandlerFunc {
	return func(c *gin.Context) {
		val, exists := c.Get(claimsKey)
		if !exists {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "not authenticated"})
			return
		}

		userClaims, ok := val.(*models.Claims)
		if !ok {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "invalid claims"})
			return
		}

		// Super admins bypass all role checks.
		if userClaims.IsSuperAdmin {
			c.Next()
			return
		}

		// Check if any of the user's roles match the required role.
		for _, r := range userClaims.Roles {
			if models.Role(r) == role {
				c.Next()
				return
			}
		}

		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "insufficient permissions"})
	}
}

// GetClaims extracts the authenticated Claims from the Gin context.
// Returns false if no claims are present (unauthenticated request).
func GetClaims(c *gin.Context) (*models.Claims, bool) {
	val, exists := c.Get(claimsKey)
	if !exists {
		return nil, false
	}
	claims, ok := val.(*models.Claims)
	return claims, ok
}