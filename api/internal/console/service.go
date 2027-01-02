// Package console is Trazo's own back office: the people who run Trazo (the
// platform admins, in their own table) create companies, suspend them, set
// their plan and see how much they use Trazo. It never reads a company's
// inventory, and its session is separate from the companies' sessions.
//
// Support: a company's admin can allow Trazo's support for some days
// (organizations.support_access_until, logged in the company's sign-in log).
// The console shows that permission; looking inside a company with it is
// not built yet.
package console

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

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/platform/ratelimit"
)

// Console sessions are shorter than the companies': they can do more.
const (
	sessionIdle       = 12 * time.Hour
	sessionMax        = 7 * 24 * time.Hour
	sessionRenewEvery = 10 * time.Minute
	invitationLife    = 7 * 24 * time.Hour
)

var (
	loginEmailRule = ratelimit.Rule{Bucket: "console_login_email", Max: 5, Window: 15 * time.Minute}
	loginIPRule    = ratelimit.Rule{Bucket: "console_login_ip", Max: 20, Window: 15 * time.Minute}
)

// Plans a company can be on (the same as the CHECK on organizations).
var Plans = []string{"pilot", "monthly", "on_premise"}

var (
	ErrInvalidCredentials = errors.New("wrong email or password")
	ErrNoSession          = errors.New("sign in to the console")
	ErrNotFound           = errors.New("the company does not exist")
	ErrNoChange           = errors.New("the company already has that status")
	ErrPendingInvite      = errors.New("that email already has a pending invitation")
)

type TooManyAttemptsError struct{ Wait time.Duration }

func (e *TooManyAttemptsError) Error() string { return "too many failed attempts, wait a few minutes" }

type ValidationError struct{ Fields map[string]string }

func (e *ValidationError) Error() string { return fmt.Sprintf("invalid input: %v", e.Fields) }

// Admin is the platform admin of a console session.
type Admin struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Email string    `json:"email"`
}

// Org is a company as the console sees it: no inventory, only its status
// and how much it is used.
type Org struct {
	ID                 uuid.UUID  `json:"id"`
	Name               string     `json:"name"`
	Status             string     `json:"status"`
	Plan               string     `json:"plan"`
	CreatedAt          time.Time  `json:"created_at"`
	SuspendedAt        *time.Time `json:"suspended_at"`
	SupportAccessUntil *time.Time `json:"support_access_until"`
	Users              int        `json:"users"`
	Sites              int        `json:"sites"`
	LastUsedAt         *time.Time `json:"last_used_at"`
}

type OrgAdmin struct {
	ID         uuid.UUID  `json:"id"`
	Name       string     `json:"name"`
	Email      *string    `json:"email"`
	Active     bool       `json:"active"`
	LastSignIn *time.Time `json:"last_sign_in"`
}

type OrgSite struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Active bool      `json:"active"`
}

type OrgInvitation struct {
	ID        uuid.UUID `json:"id"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

// OrgDetail is GET /console/orgs/{id}.
type OrgDetail struct {
	Org
	Admins      []OrgAdmin      `json:"admins"`
	SitesList   []OrgSite       `json:"site_list"`
	Invitations []OrgInvitation `json:"invitations"`
}

type Event struct {
	ID        uuid.UUID  `json:"id"`
	Kind      string     `json:"kind"`
	Email     *string    `json:"email"`
	Detail    *string    `json:"detail"`
	IP        *string    `json:"ip"`
	CreatedAt time.Time  `json:"created_at"`
	AdminName *string    `json:"admin_name"`
	OrgName   *string    `json:"org_name"`
	OrgID     *uuid.UUID `json:"org_id"`
}

// NewOrgInput is the body of POST /console/orgs: the company, its first site
// and the email of its first admin, who gets an invitation.
type NewOrgInput struct {
	Company    string `json:"company"`
	Site       string `json:"site"`
	AdminEmail string `json:"admin_email"`
	Plan       string `json:"plan"`
}

// Invited is a company (or an admin invitation) with the link to send, shown once.
type Invited struct {
	Org  Org    `json:"organization"`
	Link string `json:"link"`
}

type Service struct {
	repo   *Repo
	limits *ratelimit.Limiter
	appURL string
	now    func() time.Time
}

func NewService(repo *Repo, appURL string) *Service {
	return &Service{repo: repo, limits: ratelimit.New(repo.pool), appURL: strings.TrimRight(appURL, "/"), now: time.Now}
}

// Login checks a platform admin's email and password. It counts failures
// like the companies' sign-in, with its own, lower limits.
func (s *Service) Login(ctx context.Context, email, password string, client auth.Client) (auth.NewSession, Admin, error) {
	email, err := auth.NormalizeEmail(email)
	if err != nil {
		return auth.NewSession{}, Admin{}, ErrInvalidCredentials
	}
	for _, check := range []struct {
		rule ratelimit.Rule
		key  string
	}{{loginEmailRule, email}, {loginIPRule, client.IP}} {
		res, err := s.limits.Blocked(ctx, check.rule, check.key)
		if err != nil {
			log.Printf("console: reading the login limit: %v", err)
		}
		if !res.Allowed {
			s.log(ctx, nil, &email, nil, "login_blocked", nil, client)
			return auth.NewSession{}, Admin{}, &TooManyAttemptsError{Wait: res.RetryAfter}
		}
	}
	id, hash, active, err := s.repo.Credentials(ctx, email)
	if err != nil && !errors.Is(err, errNotFound) {
		return auth.NewSession{}, Admin{}, err
	}
	ok := auth.PasswordMatches(hash, password) && active
	if !ok {
		for _, hit := range []struct {
			rule ratelimit.Rule
			key  string
		}{{loginEmailRule, email}, {loginIPRule, client.IP}} {
			if _, err := s.limits.Hit(ctx, hit.rule, hit.key); err != nil {
				log.Printf("console: counting a failed login: %v", err)
			}
		}
		s.log(ctx, nil, &email, nil, "login_failed", nil, client)
		return auth.NewSession{}, Admin{}, ErrInvalidCredentials
	}
	if err := s.limits.Reset(ctx, loginEmailRule, email); err != nil {
		log.Printf("console: clearing the login limit: %v", err)
	}
	if err := s.repo.DeleteExpiredSessions(ctx); err != nil {
		log.Printf("console: deleting expired sessions: %v", err)
	}
	token := rand.Text()
	expires := s.now().Add(sessionIdle)
	if err := s.repo.CreateSession(ctx, hashToken(token), id, expires, client); err != nil {
		return auth.NewSession{}, Admin{}, err
	}
	s.log(ctx, &id, &email, nil, "login_ok", nil, client)
	admin, err := s.repo.SessionAdmin(ctx, hashToken(token))
	return auth.NewSession{Token: token, Expires: expires}, admin, err
}

func (s *Service) Logout(ctx context.Context, token string) error {
	return s.repo.DeleteSession(ctx, hashToken(token))
}

// Session returns the admin of a console token and, when it was renewed,
// its new expiry.
func (s *Service) Session(ctx context.Context, token string) (Admin, *time.Time, error) {
	hash := hashToken(token)
	admin, lastSeen, err := s.repo.Session(ctx, hash)
	if err != nil {
		return Admin{}, nil, err
	}
	if s.now().Sub(lastSeen) < sessionRenewEvery {
		return admin, nil, nil
	}
	if err := s.repo.RenewSession(ctx, hash, sessionIdle, sessionMax); err != nil {
		log.Printf("console: renewing a session: %v", err)
		return admin, nil, nil
	}
	expires := s.now().Add(sessionIdle)
	return admin, &expires, nil
}

func (s *Service) Orgs(ctx context.Context) ([]Org, error) { return s.repo.Orgs(ctx) }

func (s *Service) Org(ctx context.Context, id uuid.UUID) (OrgDetail, error) {
	return s.repo.Org(ctx, id)
}

func (s *Service) Events(ctx context.Context) ([]Event, error) { return s.repo.Events(ctx, 200) }

// CreateOrg creates the company with its first site and invites its admin.
func (s *Service) CreateOrg(ctx context.Context, admin Admin, in NewOrgInput, client auth.Client) (Invited, error) {
	fields := map[string]string{}
	company, site := strings.TrimSpace(in.Company), strings.TrimSpace(in.Site)
	if company == "" {
		fields["company"] = "required"
	}
	if site == "" {
		site = auth.DefaultSiteName
	}
	email, err := auth.NormalizeEmail(in.AdminEmail)
	if err != nil {
		fields["admin_email"] = "invalid_email"
	}
	if in.Plan == "" {
		in.Plan = "pilot"
	}
	if !validPlan(in.Plan) {
		fields["plan"] = "invalid_option"
	}
	if len(fields) > 0 {
		return Invited{}, &ValidationError{Fields: fields}
	}
	token := rand.Text()
	orgID, err := s.repo.CreateOrg(ctx, company, site, in.Plan, email, hashToken(token), s.now().Add(invitationLife))
	if err != nil {
		return Invited{}, err
	}
	s.log(ctx, &admin.ID, &email, &orgID, "org_created", &company, client)
	detail, err := s.repo.Org(ctx, orgID)
	return Invited{Org: detail.Org, Link: s.link(token)}, err
}

// InviteAdmin invites one more admin to a company (the first one lost the
// link, or someone else takes over).
func (s *Service) InviteAdmin(ctx context.Context, admin Admin, orgID uuid.UUID, rawEmail string, client auth.Client) (Invited, error) {
	email, err := auth.NormalizeEmail(rawEmail)
	if err != nil {
		return Invited{}, &ValidationError{Fields: map[string]string{"email": "invalid_email"}}
	}
	token := rand.Text()
	if err := s.repo.InviteAdmin(ctx, orgID, email, hashToken(token), s.now().Add(invitationLife)); err != nil {
		return Invited{}, err
	}
	s.log(ctx, &admin.ID, &email, &orgID, "admin_invited", nil, client)
	detail, err := s.repo.Org(ctx, orgID)
	return Invited{Org: detail.Org, Link: s.link(token)}, err
}

// SetStatus suspends a company (its people are signed out and cannot sign
// in; nothing is deleted) or reactivates it.
func (s *Service) SetStatus(ctx context.Context, admin Admin, orgID uuid.UUID, suspend bool, client auth.Client) (OrgDetail, error) {
	status, kind := "active", "org_reactivated"
	if suspend {
		status, kind = "suspended", "org_suspended"
	}
	if err := s.repo.SetStatus(ctx, orgID, status); err != nil {
		return OrgDetail{}, err
	}
	s.log(ctx, &admin.ID, nil, &orgID, kind, nil, client)
	return s.repo.Org(ctx, orgID)
}

func (s *Service) SetPlan(ctx context.Context, admin Admin, orgID uuid.UUID, plan string, client auth.Client) (OrgDetail, error) {
	if !validPlan(plan) {
		return OrgDetail{}, &ValidationError{Fields: map[string]string{"plan": "invalid_option"}}
	}
	if err := s.repo.SetPlan(ctx, orgID, plan); err != nil {
		return OrgDetail{}, err
	}
	s.log(ctx, &admin.ID, nil, &orgID, "plan_changed", &plan, client)
	return s.repo.Org(ctx, orgID)
}

// CreatePlatformAdmin adds a platform admin, or resets the password of one
// that exists. It is only called from cmd/console-admin, on the server.
func (s *Service) CreatePlatformAdmin(ctx context.Context, name, rawEmail, password string) error {
	email, err := auth.NormalizeEmail(rawEmail)
	if err != nil {
		return &ValidationError{Fields: map[string]string{"email": "invalid_email"}}
	}
	if strings.TrimSpace(name) == "" {
		return &ValidationError{Fields: map[string]string{"name": "required"}}
	}
	if problem := auth.ValidatePassword(password); problem != "" {
		return &ValidationError{Fields: map[string]string{"password": problem}}
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	return s.repo.UpsertAdmin(ctx, strings.TrimSpace(name), email, hash)
}

func (s *Service) log(ctx context.Context, adminID *uuid.UUID, email *string, orgID *uuid.UUID, kind string, detail *string, client auth.Client) {
	if err := s.repo.LogEvent(ctx, adminID, email, orgID, kind, detail, client.IP); err != nil {
		log.Printf("console: writing the log: %v", err)
	}
}

func (s *Service) link(token string) string { return s.appURL + "/invite/" + token }

func validPlan(p string) bool {
	for _, v := range Plans {
		if v == p {
			return true
		}
	}
	return false
}

func hashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}
