// Business rules of the auth module: sign-up, login, logout and sessions.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/google/uuid"
)

// sessionDuration is how long a session lasts from login. After that the user
// has to sign in again.
const sessionDuration = 7 * 24 * time.Hour

// Failed login limit: 5 per email every 15 minutes.
const (
	maxLoginFailures   = 5
	loginFailureWindow = 15 * time.Minute
)

// DefaultSiteName is the name of the first site when sign-up does not send one.
const DefaultSiteName = "Main site"

var (
	// ErrInvalidCredentials is the same error for "the email does not exist",
	// "the password is wrong" and "the user is deactivated". If they were
	// different messages, anyone could find out which emails have an account.
	ErrInvalidCredentials = errors.New("wrong email or password")
)

// TooManyAttemptsError says how long to wait before trying again.
type TooManyAttemptsError struct {
	Wait time.Duration
}

func (e *TooManyAttemptsError) Error() string {
	return "too many failed attempts, wait a few minutes"
}

// ValidationError gathers every invalid field, as problem codes (same as in
// products) that the frontend translates.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("invalid input: %v", e.Fields)
}

// SignupInput is the body of POST /auth/signup.
type SignupInput struct {
	Company  string `json:"company"`
	Site     string `json:"site"` // optional, DefaultSiteName by default
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

// LoginInput is the body of POST /auth/login.
type LoginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// Ref is an id with its name (organization or site).
type Ref struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// ProfileUser is the user shown in GET /me.
type ProfileUser struct {
	ID     uuid.UUID  `json:"id"`
	Name   string     `json:"name"`
	Email  *string    `json:"email"`
	Role   string     `json:"role"`
	SiteID *uuid.UUID `json:"site_id"`
}

// Profile is the response of GET /me, of login and of sign-up.
type Profile struct {
	User         ProfileUser `json:"user"`
	Organization Ref         `json:"organization"`
	Site         *Ref        `json:"site"` // null for an admin of every site
}

// Service holds the auth rules.
type Service struct {
	repo     *Repo
	attempts *limiter
	now      func() time.Time
}

func NewService(repo *Repo) *Service {
	return &Service{
		repo:     repo,
		attempts: newLimiter(maxLoginFailures, loginFailureWindow),
		now:      time.Now,
	}
}

// Signup creates a new company with its admin and leaves the session started.
// It returns the token that goes in the cookie.
//
// TODO(auth): sign-up answers "email_in_use" if the email already exists, so
// it does reveal which emails have an account. Closing that needs email
// verification (sending a link) before creating the company, plus an attempt
// limit.
func (s *Service) Signup(ctx context.Context, in SignupInput) (string, Profile, error) {
	clean, err := validateSignup(in)
	if err != nil {
		return "", Profile{}, err
	}

	orgID, userID, err := s.repo.SignupCompany(ctx, clean)
	if err != nil {
		return "", Profile{}, err
	}

	token, err := s.newSession(ctx, orgID, userID)
	if err != nil {
		return "", Profile{}, err
	}
	profile, err := s.repo.Profile(ctx, orgID, userID)
	return token, profile, err
}

// Login checks email and password and creates a session.
func (s *Service) Login(ctx context.Context, in LoginInput) (string, Profile, error) {
	email, err := NormalizeEmail(in.Email)
	if err != nil {
		// A malformed email cannot have an account: the usual error.
		return "", Profile{}, ErrInvalidCredentials
	}

	if blocked, wait := s.attempts.blocked(email); blocked {
		return "", Profile{}, &TooManyAttemptsError{Wait: wait}
	}

	c, err := s.repo.Credentials(ctx, email)
	switch {
	case errors.Is(err, errEmailNotFound):
		passwordMatches(dummyHash(), in.Password) // spend the same time (see dummyHash)
		s.attempts.fail(email)
		return "", Profile{}, ErrInvalidCredentials
	case err != nil:
		return "", Profile{}, err
	}

	// The password is compared even if the user is deactivated, so that it
	// takes the same time in every case.
	ok := passwordMatches(c.PasswordHash, in.Password)
	if !ok || !c.Active {
		s.attempts.fail(email)
		return "", Profile{}, ErrInvalidCredentials
	}
	s.attempts.succeed(email)

	// We use each login to sweep expired sessions. If it fails it is not a big
	// deal: only some garbage stays in the table.
	if err := s.repo.DeleteExpiredSessions(ctx); err != nil {
		log.Printf("auth: deleting expired sessions: %v", err)
	}

	token, err := s.newSession(ctx, c.OrgID, c.UserID)
	if err != nil {
		return "", Profile{}, err
	}
	profile, err := s.repo.Profile(ctx, c.OrgID, c.UserID)
	return token, profile, err
}

// Logout deletes the token's session. If the token does not exist, nothing happens.
func (s *Service) Logout(ctx context.Context, token string) error {
	return s.repo.DeleteSession(ctx, hashToken(token))
}

// SessionFromToken is used by the middleware: it says whose token it is, or
// errInvalidSession if it is no good.
func (s *Service) SessionFromToken(ctx context.Context, token string) (Session, error) {
	return s.repo.Session(ctx, hashToken(token))
}

// Profile builds the response of GET /me.
func (s *Service) Profile(ctx context.Context, session Session) (Profile, error) {
	return s.repo.Profile(ctx, session.OrgID, session.UserID)
}

// newSession generates a random token, stores its hash and returns the token.
//
// rand.Text (Go 1.24+) gives 26 characters with 128 bits of randomness from
// the operating system: impossible to guess. The original token only travels
// in the cookie; the database keeps the hash.
func (s *Service) newSession(ctx context.Context, orgID, userID uuid.UUID) (string, error) {
	token := rand.Text()
	expires := s.now().Add(sessionDuration)
	if err := s.repo.CreateSession(ctx, hashToken(token), orgID, userID, expires); err != nil {
		return "", err
	}
	return token, nil
}

// hashToken computes the token's SHA-256. SHA-256 (fast) is enough here and
// bcrypt (slow) is not needed: the token already has 128 bits of randomness, so
// there is no dictionary to guess it with, as there is with passwords.
func hashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// validateSignup cleans the input, checks everything and computes the hash.
func validateSignup(in SignupInput) (cleanSignup, error) {
	fields := map[string]string{}

	clean := cleanSignup{
		Company: strings.TrimSpace(in.Company),
		Site:    strings.TrimSpace(in.Site),
		Name:    strings.TrimSpace(in.Name),
	}
	if clean.Company == "" {
		fields["company"] = "required"
	}
	if clean.Site == "" {
		clean.Site = DefaultSiteName
	}
	if clean.Name == "" {
		fields["name"] = "required"
	}
	email, err := NormalizeEmail(in.Email)
	if err != nil {
		fields["email"] = "invalid_email"
	}
	clean.Email = email
	if problem := ValidatePassword(in.Password); problem != "" {
		fields["password"] = problem
	}
	if len(fields) > 0 {
		return cleanSignup{}, &ValidationError{Fields: fields}
	}

	hash, err := HashPassword(in.Password)
	if err != nil {
		return cleanSignup{}, err
	}
	clean.PasswordHash = hash
	return clean, nil
}
