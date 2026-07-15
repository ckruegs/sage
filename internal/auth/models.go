// Package auth provides JWT generation and verification, password hashing,
// token revocation via Redis, and the Gin authentication middleware.
package auth

import "sage/internal/models"

// The following type aliases re-export models from the models package so that
// callers only need to import the auth package rather than both auth and models.

// User is an alias for models.User.
type User = models.User

// Role is an alias for models.Role.
type Role = models.Role

// Claims is an alias for models.Claims.
type Claims = models.Claims

// LoginRequest is an alias for models.LoginRequest.
type LoginRequest = models.LoginRequest

// LoginResponse is an alias for models.LoginResponse.
type LoginResponse = models.LoginResponse

// UserInfo is an alias for models.UserInfo.
type UserInfo = models.UserInfo

const (
	RoleSuperAdmin = models.RoleSuperAdmin
	RoleOrgAdmin   = models.RoleOrgAdmin
	RoleTeamAdmin  = models.RoleTeamAdmin
	RoleTeamUser   = models.RoleTeamUser
)