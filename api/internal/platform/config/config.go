// Configuration loading from environment variables.
package config

import (
	"errors"
	"os"
)

// Config has everything the API needs to know about the environment it runs in.
type Config struct {
	Port        string // HTTP port, 8080 by default
	DatabaseURL string // Postgres connection string (required)

	// DevMode is turned on with TRAZO_DEV_MODE=true and is only for your machine:
	//   - it accepts the X-Org-ID header on requests without a session (as before login)
	//   - the session cookie goes without Secure, so it works with http://localhost
	// It is off by default, so that hole does not exist in production.
	DevMode bool
}

// Load reads the environment variables. It returns an error if something
// required is missing, so the server fails at startup and not at the first request.
func Load() (Config, error) {
	cfg := Config{
		Port:        os.Getenv("PORT"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		DevMode:     os.Getenv("TRAZO_DEV_MODE") == "true",
	}
	if cfg.Port == "" {
		cfg.Port = "8080"
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("the DATABASE_URL environment variable is missing (see api/.env.example)")
	}
	return cfg, nil
}
