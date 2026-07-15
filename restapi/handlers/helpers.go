// Package handlers contains Gin HTTP handler implementations for all Sage
// REST API endpoints.
package handlers

import (
	"sage/internal/models"

	"github.com/gin-gonic/gin"
)

const claimsKey = "claims"

// claimsFromContext extracts the authenticated JWT claims stored in the Gin
// context by the auth middleware. Returns nil if no claims are present,
// which indicates an unauthenticated request.
func claimsFromContext(c *gin.Context) *models.Claims {
	val, exists := c.Get(claimsKey)
	if !exists {
		return nil
	}
	claims, ok := val.(*models.Claims)
	if !ok {
		return nil
	}
	return claims
}