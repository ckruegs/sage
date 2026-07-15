// Package auth provides JWT generation and verification, password hashing,
// token revocation via Redis, and the Gin authentication middleware.
package auth

import (
	"context"
	"fmt"
	"time"

	"github.com/go-redis/redis/v8"
)

const revokedTokenPrefix = "revoked_token:"

// TokenRevoker tracks revoked JWT token IDs in Redis so that logged-out
// tokens cannot be reused before their natural expiry.
type TokenRevoker struct {
	rdb *redis.Client
}

// NewTokenRevoker creates a TokenRevoker backed by the given Redis client.
func NewTokenRevoker(rdb *redis.Client) *TokenRevoker {
	return &TokenRevoker{rdb: rdb}
}

// Revoke stores the token ID in Redis with a TTL matching the token's
// remaining lifetime so the entry is automatically cleaned up after expiry.
func (r *TokenRevoker) Revoke(ctx context.Context, tokenID, userID string, expiry time.Time) error {
	ttl := time.Until(expiry)
	if ttl <= 0 {
		return nil
	}
	key := fmt.Sprintf("%s%s", revokedTokenPrefix, tokenID)
	return r.rdb.Set(ctx, key, userID, ttl).Err()
}

// IsRevoked reports whether the given token ID has been revoked.
func (r *TokenRevoker) IsRevoked(ctx context.Context, tokenID string) (bool, error) {
	key := fmt.Sprintf("%s%s", revokedTokenPrefix, tokenID)
	err := r.rdb.Get(ctx, key).Err()
	if err == redis.Nil {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}