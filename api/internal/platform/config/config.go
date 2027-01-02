// Configuration loading from environment variables.
package config

import (
	"errors"
	"net/url"
	"os"
	"strings"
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

	// AppURL is the public address of the web app, without a trailing slash
	// (TRAZO_APP_URL). It goes inside the QR of every printed label, so in
	// production it must be the real domain: a label printed with the wrong
	// one points nowhere. By default, the Vite dev server.
	AppURL string

	// TrustProxy is turned on with TRAZO_TRUST_PROXY=true when the API runs
	// behind a reverse proxy (Caddy, nginx): the client's address is then read
	// from X-Forwarded-For, for the rate limits and the sign-in log. Without a
	// proxy it must stay off, or anyone could pick the address they want.
	TrustProxy bool

	// SignupEnabled (TRAZO_SIGNUP_ENABLED=true) opens the public sign-up,
	// where anyone creates a company. Off by default: in production the
	// companies are created from the platform console.
	SignupEnabled bool
}

// Load reads the environment variables. It returns an error if something
// required is missing, so the server fails at startup and not at the first request.
func Load() (Config, error) {
	cfg := Config{
		Port:        os.Getenv("PORT"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		DevMode:     os.Getenv("TRAZO_DEV_MODE") == "true",
		AppURL:      strings.TrimRight(os.Getenv("TRAZO_APP_URL"), "/"),
		TrustProxy:  os.Getenv("TRAZO_TRUST_PROXY") == "true",

		SignupEnabled: os.Getenv("TRAZO_SIGNUP_ENABLED") == "true",
	}
	if cfg.Port == "" {
		cfg.Port = "8080"
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("the DATABASE_URL environment variable is missing (see api/.env.example)")
	}
	if cfg.AppURL == "" {
		cfg.AppURL = "http://localhost:5173"
	}
	if u, err := url.Parse(cfg.AppURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return Config{}, errors.New("TRAZO_APP_URL must be an absolute address such as https://app.example.com")
	}
	return cfg, nil
}
