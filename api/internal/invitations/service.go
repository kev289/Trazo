// Package invitations lets a company admin invite people by email: Trazo
// makes a link, the admin sends it (by mail, chat or however they like), and
// whoever opens it picks their name and password. The admin never sets or
// sees someone else's password.
//
// Trazo does not send the mail yet: the link is shown once to the admin.
package invitations

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/auth"
)

// An invitation can be used for this long after it is made.
const invitationLife = 7 * 24 * time.Hour

var (
	ErrNotFound = errors.New("the invitation does not exist")
	// ErrUnusable is the same answer for a link that was used, revoked,
	// expired or never existed: the link is simply no good.
	ErrUnusable      = errors.New("the invitation link is no good")
	ErrSiteNotFound  = errors.New("the site does not exist")
	ErrSiteInactive  = errors.New("the site is deactivated")
	ErrPendingInvite = errors.New("that email already has a pending invitation")
)

type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("invalid input: %v", e.Fields)
}

// Input is the body of POST /invitations.
type Input struct {
	Email  string     `json:"email"`
	Role   string     `json:"role"`
	SiteID *uuid.UUID `json:"site_id"`
}

// Invitation is a pending invitation as the admin sees it.
type Invitation struct {
	ID            uuid.UUID  `json:"id"`
	Email         string     `json:"email"`
	Role          string     `json:"role"`
	SiteID        *uuid.UUID `json:"site_id"`
	SiteName      *string    `json:"site_name"`
	CreatedAt     time.Time  `json:"created_at"`
	ExpiresAt     time.Time  `json:"expires_at"`
	CreatedByName *string    `json:"created_by_name"`
}

// Created is the answer of POST /invitations: the invitation and its link,
// which is shown only this once (Trazo keeps the hash, not the token).
type Created struct {
	Invitation Invitation `json:"invitation"`
	Link       string     `json:"link"`
}

// Preview is what the person who opens the link sees before accepting.
type Preview struct {
	Company  string  `json:"company"`
	Email    string  `json:"email"`
	Role     string  `json:"role"`
	SiteName *string `json:"site_name"`
}

// AcceptInput is the body of POST /auth/invitations/{token}/accept.
type AcceptInput struct {
	Name     string `json:"name"`
	Password string `json:"password"`
}

type Service struct {
	repo   *Repo
	auth   *auth.Service
	appURL string
	now    func() time.Time
}

// NewService builds the service. appURL is the web app's address
// (TRAZO_APP_URL): the link points there.
func NewService(repo *Repo, authSvc *auth.Service, appURL string) *Service {
	return &Service{repo: repo, auth: authSvc, appURL: strings.TrimRight(appURL, "/"), now: time.Now}
}

// Create makes an invitation and its link.
func (s *Service) Create(ctx context.Context, orgID, adminID uuid.UUID, in Input) (Created, error) {
	fields := map[string]string{}
	email, err := auth.NormalizeEmail(in.Email)
	if err != nil {
		fields["email"] = "invalid_email"
	}
	switch in.Role {
	case auth.RoleAdmin:
		in.SiteID = nil // an admin works with every site
	case auth.RoleOperator:
		if in.SiteID == nil {
			fields["site_id"] = "site_required"
		}
	default:
		fields["role"] = "invalid_role"
	}
	if len(fields) > 0 {
		return Created{}, &ValidationError{Fields: fields}
	}
	token := rand.Text()
	id, err := s.repo.Create(ctx, orgID, adminID, email, in.Role, in.SiteID, hashToken(token), s.now().Add(invitationLife))
	if err != nil {
		return Created{}, err
	}
	inv, err := s.repo.Get(ctx, orgID, id)
	if err != nil {
		return Created{}, err
	}
	return Created{Invitation: inv, Link: s.appURL + "/invite/" + token}, nil
}

func (s *Service) List(ctx context.Context, orgID uuid.UUID) ([]Invitation, error) {
	return s.repo.List(ctx, orgID)
}

func (s *Service) Revoke(ctx context.Context, orgID, id uuid.UUID) error {
	return s.repo.Revoke(ctx, orgID, id)
}

// Preview says what the link is for, or ErrUnusable.
func (s *Service) Preview(ctx context.Context, token string) (Preview, error) {
	return s.repo.Preview(ctx, hashToken(token))
}

// Accept creates the user of the invitation and opens their session.
func (s *Service) Accept(ctx context.Context, token string, in AcceptInput, client auth.Client) (auth.NewSession, auth.Profile, error) {
	fields := map[string]string{}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		fields["name"] = "required"
	} else if len([]rune(name)) > 120 {
		fields["name"] = "too_long"
	}
	if problem := auth.ValidatePassword(in.Password); problem != "" {
		fields["password"] = problem
	}
	if len(fields) > 0 {
		return auth.NewSession{}, auth.Profile{}, &ValidationError{Fields: fields}
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		return auth.NewSession{}, auth.Profile{}, err
	}
	orgID, userID, email, err := s.repo.Accept(ctx, hashToken(token), name, hash)
	if err != nil {
		return auth.NewSession{}, auth.Profile{}, err
	}
	return s.auth.StartSession(ctx, orgID, userID, email, client)
}

func hashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}
