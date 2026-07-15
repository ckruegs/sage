// Package config loads application configuration from environment variables.
// All settings have sensible defaults for local development; production
// deployments should override them via environment variables or a .env file.
// See .env.example for the full list of supported variables.
package config

import (
	"os"
	"strconv"
)

// Config holds all application configuration loaded from environment variables.
type Config struct {
	// Environment is the deployment environment (e.g. "development", "production").
	Environment string
	// MongoURI is the MongoDB connection string including credentials.
	MongoURI string
	// MongoDB is the name of the MongoDB database.
	MongoDB string
	// MongoCollection is the name of the certificates collection.
	MongoCollection string
	// RedisAddr is the Redis server address in host:port format.
	RedisAddr string
	// RedisPassword is the Redis AUTH password (empty string if none).
	RedisPassword string
	// RedisDB is the Redis logical database index.
	RedisDB int
	// JWTSecret is the HMAC secret used to sign and verify JWT tokens.
	// Must be set to a long random string in production.
	JWTSecret          string
	JWTExpirationHours int
	GRPCPort           int
	RESTAPIPort        int
	// AlertDefaultEmail is the fallback email address that receives all
	// certificate expiry alerts regardless of org or ownership.
	AlertDefaultEmail string
}

// Load reads configuration from environment variables and returns a populated
// Config. It never returns an error in the current implementation but the
// signature is retained for future validation.
func Load() (*Config, error) {
	cfg := &Config{
		Environment:        getEnv("ENVIRONMENT", "development"),
		MongoURI:           getEnv("MONGODB_URI", "mongodb://localhost:27017"),
		MongoDB:            getEnv("MONGODB_DATABASE", "sage"),
		MongoCollection:    getEnv("MONGODB_COLLECTION", "certificates"),
		RedisAddr:          getEnv("REDIS_ADDR", "localhost:6379"),
		RedisPassword:      getEnv("REDIS_PASSWORD", ""),
		RedisDB:            getEnvInt("REDIS_DB", 0),
		JWTSecret:          getEnv("JWT_SECRET", ""),
		JWTExpirationHours: getEnvInt("JWT_EXPIRATION_HOURS", 24),
		GRPCPort:           getEnvInt("GRPC_PORT", 50051),
		RESTAPIPort:        getEnvInt("RESTAPI_PORT", 8080),
		AlertDefaultEmail:  getEnv("ALERT_DEFAULT_EMAIL", ""),
	}
	return cfg, nil
}

// getEnv returns the value of the environment variable named by key, or
// defaultVal if the variable is unset or empty.
func getEnv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}

// getEnvInt returns the integer value of the environment variable named by
// key, or defaultVal if the variable is unset, empty, or not a valid integer.
func getEnvInt(key string, defaultVal int) int {
	if val := os.Getenv(key); val != "" {
		if i, err := strconv.Atoi(val); err == nil {
			return i
		}
	}
	return defaultVal
}