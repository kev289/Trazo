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

	"github.com/kev289/trazo/api/internal/platform/ratelimit"
)

// A session ends after sessionIdle without being used, and never lasts more
// than sessionMax from the login, used or not. While it is used, its expiry
// moves forward, at most once every sessionRenewEvery (so a request does not
// always write to the database).
const (
	sessionIdle       = 7 * 24 * time.Hour
	sessionMax        = 30 * 24 * time.Hour
	sessionRenewEvery = time.Hour
)

// The limits of the sign-in and of the password change. Failed logins count
// per email (someone trying passwords on one account) and per IP (someone
// trying one password on many accounts). A whole office can share one IP, so
// that limit is higher.
var (
	loginEmailRule = ratelimit.Rule{Bucket: "login_email", Max: 5, Window: 15 * time.Minute}
	loginIPRule    = ratelimit.Rule{Bucket: "login_ip", Max: 50, Window: 15 * time.Minute}
	passwordRule   = ratelimit.Rule{Bucket: "password_user", Max: 5, Window: 15 * time.Minute}
)

// DefaultSiteName is the name of the first site when sign-up does not send one.
const DefaultSiteName = "Main site"

var (
	// ErrInvalidCredentials is the same error for "the email does not exist",
	// "the password is wrong" and "the user is deactivated". If they were
	// different messages, anyone could find out which emails have an account.
	ErrInvalidCredentials = errors.New("wrong email or password")

	// ErrOrgSuspended is only answered after the password was right, so it
	// reveals nothing to whoever does not know it.
	ErrOrgSuspended = errors.New("the company is suspended")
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

// PasswordInput is the body of POST /me/password.
type PasswordInput struct {
	Current string `json:"current_password"`
	New     string `json:"new_password"`
}

// Client is where a request comes from: it goes in the session and in the
// sign-in log.
type Client struct {
	IP        string
	UserAgent string
}

// Event is one line of the sign-in log (GET /security/events).
type Event struct {
	ID        uuid.UUID  `json:"id"`
	Kind      string     `json:"kind"`
	Email     *string    `json:"email"`
	IP        *string    `json:"ip"`
	UserAgent *string    `json:"user_agent"`
	CreatedAt time.Time  `json:"created_at"`
	UserID    *uuid.UUID `json:"user_id"`
	UserName  *string    `json:"user_name"`
}

// Kinds of event in the log (the same as the CHECK on auth_events).
const (
	EventLoginOK         = "login_ok"
	EventLoginFailed     = "login_failed"
	EventLoginBlocked    = "login_blocked"
	EventPasswordChanged = "password_changed"
	EventLogoutAll       = "logout_all"
	EventSupportGranted  = "support_granted"
	EventSupportRevoked  = "support_revoked"
)

// The longest a company's admin can allow Trazo's support at once.
const maxSupportDays = 30

// NewSession is a session just opened: the token for the cookie and when it expires.
type NewSession struct {
	Token   string
	Expires time.Time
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
	repo   *Repo
	limits *ratelimit.Limiter
	now    func() time.Time
}

func NewService(repo *Repo) *Service {
	return &Service{repo: repo, limits: ratelimit.New(repo.pool), now: time.Now}
}

// Signup creates a new company with its admin and leaves the session started.
// It returns the token that goes in the cookie.
//
// TODO(auth): sign-up answers "email_in_use" if the email already exists, so
// it does reveal which emails have an account. Closing that needs email
// verification (sending a link) before creating the company, plus an attempt
// limit.
func (s *Service) Signup(ctx context.Context, in SignupInput, client Client) (NewSession, Profile, error) {
	clean, err := validateSignup(in)
	if err != nil {
		return NewSession{}, Profile{}, err
	}

	orgID, userID, err := s.repo.SignupCompany(ctx, clean)
	if err != nil {
		return NewSession{}, Profile{}, err
	}

	session, err := s.newSession(ctx, orgID, userID, client)
	if err != nil {
		return NewSession{}, Profile{}, err
	}
	profile, err := s.repo.Profile(ctx, orgID, userID)
	return session, profile, err
}

// Login checks email and password and creates a session. Every attempt goes
// to the sign-in log of the account's organization.
func (s *Service) Login(ctx context.Context, in LoginInput, client Client) (NewSession, Profile, error) {
	email, err := NormalizeEmail(in.Email)
	if err != nil {
		// A malformed email cannot have an account: the usual error.
		return NewSession{}, Profile{}, ErrInvalidCredentials
	}

	for _, check := range []struct {
		rule ratelimit.Rule
		key  string
	}{{loginEmailRule, email}, {loginIPRule, client.IP}} {
		res, err := s.limits.Blocked(ctx, check.rule, check.key)
		if err != nil {
			log.Printf("auth: reading the login limit: %v", err)
		}
		if !res.Allowed {
			s.logAttempt(ctx, email, EventLoginBlocked, client)
			return NewSession{}, Profile{}, &TooManyAttemptsError{Wait: res.RetryAfter}
		}
	}

	c, err := s.repo.Credentials(ctx, email)
	switch {
	case errors.Is(err, errEmailNotFound):
		passwordMatches(dummyHash(), in.Password) // spend the same time (see dummyHash)
		s.failLogin(ctx, email, nil, client)
		return NewSession{}, Profile{}, ErrInvalidCredentials
	case err != nil:
		return NewSession{}, Profile{}, err
	}

	// The password is compared even if the user is deactivated, so that it
	// takes the same time in every case.
	ok := passwordMatches(c.PasswordHash, in.Password)
	if !ok || !c.Active {
		s.failLogin(ctx, email, &c, client)
		return NewSession{}, Profile{}, ErrInvalidCredentials
	}
	if err := s.limits.Reset(ctx, loginEmailRule, email); err != nil {
		log.Printf("auth: clearing the login limit: %v", err)
	}
	if !c.OrgActive {
		return NewSession{}, Profile{}, ErrOrgSuspended
	}

	// We use each login to sweep expired sessions. If it fails it is not a big
	// deal: only some garbage stays in the table.
	if err := s.repo.DeleteExpiredSessions(ctx); err != nil {
		log.Printf("auth: deleting expired sessions: %v", err)
	}

	session, err := s.newSession(ctx, c.OrgID, c.UserID, client)
	if err != nil {
		return NewSession{}, Profile{}, err
	}
	s.log(ctx, &c.OrgID, &c.UserID, &email, EventLoginOK, client)
	profile, err := s.repo.Profile(ctx, c.OrgID, c.UserID)
	return session, profile, err
}

// StartSession opens a session for a user just created elsewhere (an
// accepted invitation) and logs it as a sign-in.
func (s *Service) StartSession(ctx context.Context, orgID, userID uuid.UUID, email string, client Client) (NewSession, Profile, error) {
	session, err := s.newSession(ctx, orgID, userID, client)
	if err != nil {
		return NewSession{}, Profile{}, err
	}
	s.log(ctx, &orgID, &userID, &email, EventLoginOK, client)
	profile, err := s.repo.Profile(ctx, orgID, userID)
	return session, profile, err
}

// failLogin counts a failed login for the email and the IP, and logs it in the
// organization of the account when the email has one.
func (s *Service) failLogin(ctx context.Context, email string, c *credentials, client Client) {
	for _, hit := range []struct {
		rule ratelimit.Rule
		key  string
	}{{loginEmailRule, email}, {loginIPRule, client.IP}} {
		if _, err := s.limits.Hit(ctx, hit.rule, hit.key); err != nil {
			log.Printf("auth: counting a failed login: %v", err)
		}
	}
	if c == nil {
		s.log(ctx, nil, nil, &email, EventLoginFailed, client)
		return
	}
	s.log(ctx, &c.OrgID, &c.UserID, &email, EventLoginFailed, client)
}

// logAttempt logs a login that did not get to check the password.
func (s *Service) logAttempt(ctx context.Context, email, kind string, client Client) {
	c, err := s.repo.Credentials(ctx, email)
	if err != nil {
		s.log(ctx, nil, nil, &email, kind, client)
		return
	}
	s.log(ctx, &c.OrgID, &c.UserID, &email, kind, client)
}

// log writes one event. The log helps, but a failure to write it does not
// stop the sign-in.
func (s *Service) log(ctx context.Context, orgID, userID *uuid.UUID, email *string, kind string, client Client) {
	if err := s.repo.LogEvent(ctx, orgID, userID, email, kind, client); err != nil {
		log.Printf("auth: writing the sign-in log: %v", err)
	}
}

// Logout deletes the token's session. If the token does not exist, nothing happens.
func (s *Service) Logout(ctx context.Context, token string) error {
	return s.repo.DeleteSession(ctx, hashToken(token))
}

// LogoutAll closes every session of the user, this one included.
func (s *Service) LogoutAll(ctx context.Context, session Session, client Client) error {
	if err := s.repo.DeleteUserSessions(ctx, session.OrgID, session.UserID); err != nil {
		return err
	}
	s.log(ctx, &session.OrgID, &session.UserID, nil, EventLogoutAll, client)
	return nil
}

// ChangePassword checks the current password, saves the new one and closes
// the user's other sessions: whoever had the old password is out. The
// session that made the change stays open.
func (s *Service) ChangePassword(ctx context.Context, session Session, token string, in PasswordInput, client Client) error {
	key := session.UserID.String()
	if res, err := s.limits.Blocked(ctx, passwordRule, key); err != nil {
		log.Printf("auth: reading the password limit: %v", err)
	} else if !res.Allowed {
		return &TooManyAttemptsError{Wait: res.RetryAfter}
	}
	if problem := ValidatePassword(in.New); problem != "" {
		return &ValidationError{Fields: map[string]string{"new_password": problem}}
	}
	hash, err := s.repo.PasswordHash(ctx, session.OrgID, session.UserID)
	if err != nil {
		return err
	}
	if hash == "" {
		// An operator without email signs in with a badge: there is no password.
		return &ValidationError{Fields: map[string]string{"current_password": "no_password"}}
	}
	if !passwordMatches(hash, in.Current) {
		if _, err := s.limits.Hit(ctx, passwordRule, key); err != nil {
			log.Printf("auth: counting a failed password change: %v", err)
		}
		return &ValidationError{Fields: map[string]string{"current_password": "wrong_password"}}
	}
	newHash, err := HashPassword(in.New)
	if err != nil {
		return err
	}
	if err := s.repo.ChangePassword(ctx, session.OrgID, session.UserID, newHash, hashToken(token)); err != nil {
		return err
	}
	s.log(ctx, &session.OrgID, &session.UserID, nil, EventPasswordChanged, client)
	return nil
}

// SupportAccess is until when the company allows Trazo's support (nil: not now).
func (s *Service) SupportAccess(ctx context.Context, orgID uuid.UUID) (*time.Time, error) {
	until, err := s.repo.SupportAccess(ctx, orgID)
	if err != nil || until == nil || until.Before(s.now()) {
		return nil, err
	}
	return until, nil
}

// SetSupportAccess allows Trazo's support for days days (0 takes it back).
// The console only shows it; the company's admin is the only one who gives it.
func (s *Service) SetSupportAccess(ctx context.Context, session Session, days int, client Client) (*time.Time, error) {
	if days < 0 || days > maxSupportDays {
		return nil, &ValidationError{Fields: map[string]string{"days": "invalid_option"}}
	}
	var until *time.Time
	kind := EventSupportRevoked
	if days > 0 {
		t := s.now().Add(time.Duration(days) * 24 * time.Hour)
		until, kind = &t, EventSupportGranted
	}
	saved, err := s.repo.SetSupportAccess(ctx, session.OrgID, until)
	if err != nil {
		return nil, err
	}
	s.log(ctx, &session.OrgID, &session.UserID, nil, kind, client)
	return saved, nil
}

// Events is the organization's sign-in log, newest first.
func (s *Service) Events(ctx context.Context, orgID uuid.UUID) ([]Event, error) {
	return s.repo.Events(ctx, orgID, 200)
}

// SessionFromToken is used by the middleware: it says whose token it is, or
// errInvalidSession if it is no good. When the session was renewed, renewed
// carries its new expiry, so the cookie can be renewed too.
func (s *Service) SessionFromToken(ctx context.Context, token string) (Session, *time.Time, error) {
	hash := hashToken(token)
	session, lastSeen, err := s.repo.Session(ctx, hash)
	if err != nil {
		return Session{}, nil, err
	}
	if s.now().Sub(lastSeen) < sessionRenewEvery {
		return session, nil, nil
	}
	expires, err := s.repo.RenewSession(ctx, hash, sessionIdle, sessionMax)
	if err != nil {
		// The session is valid; failing to move its expiry is not a reason to reject it.
		log.Printf("auth: renewing a session: %v", err)
		return session, nil, nil
	}
	return session, &expires, nil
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
func (s *Service) newSession(ctx context.Context, orgID, userID uuid.UUID, client Client) (NewSession, error) {
	token := rand.Text()
	expires := s.now().Add(sessionIdle)
	if err := s.repo.CreateSession(ctx, hashToken(token), orgID, userID, expires, client); err != nil {
		return NewSession{}, err
	}
	return NewSession{Token: token, Expires: expires}, nil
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
