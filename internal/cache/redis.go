// Package cache provides a Redis client wrapper used for JWT token revocation
// and request rate limiting.
package cache

import (
	"context"
	"time"

	"github.com/go-redis/redis/v8"
	log "github.com/sirupsen/logrus"
)

// Client wraps the underlying Redis client with convenience methods.
type Client struct {
	rdb *redis.Client
}

// NewClient creates a Redis client, verifies connectivity with a ping, and
// returns the wrapped client. Returns an error if the server is unreachable.
func NewClient(addr, password string, db int) (*Client, error) {
	rdb := redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		DB:       db,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := rdb.Ping(ctx).Err(); err != nil {
		return nil, err
	}

	log.Info("Connected to Redis")
	return &Client{rdb: rdb}, nil
}

// Ping checks whether the Redis server is reachable.
func (c *Client) Ping(ctx context.Context) error {
	return c.rdb.Ping(ctx).Err()
}

// Client returns the underlying redis.Client for use by packages that require
// direct access (e.g. auth.TokenRevoker, middleware.RateLimiter).
func (c *Client) Client() *redis.Client {
	return c.rdb
}

// Close closes the Redis connection and releases associated resources.
func (c *Client) Close() error {
	return c.rdb.Close()
}