// Data access for the auth module.
//
// Unlike products, this repo receives the pool and not only the Queries,
// because sign-up needs a transaction (see SignupCompany).
package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/platform/db"
	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
)

// Repo saves and reads organizations, credentials and sessions in Postgres.
type Repo struct {
	pool *pgxpool.Pool
	q    *sqlcdb.Queries
}

func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool, q: sqlcdb.New(pool)}
}

// cleanSignup is the sign-up input already validated and with the password
// turned into a hash. The repo never sees the original password.
type cleanSignup struct {
	Company      string
	Site         string
	Name         string
	Email        string
	PasswordHash string
}

// SignupCompany creates the organization, its first site and the admin user in
// ONE transaction: either all three are created or none is. Without the
// transaction, if the user fails (for example, the email already exists), an
// orphan organization would be left with nobody who can sign in.
func (r *Repo) SignupCompany(ctx context.Context, in cleanSignup) (orgID, userID uuid.UUID, err error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	// If something goes wrong before Commit, Rollback undoes everything. After
	// a successful Commit, Rollback does nothing, so it is safe to defer it.
	defer tx.Rollback(ctx)

	// WithTx gives Queries that run inside the transaction.
	q := r.q.WithTx(tx)

	org, err := q.CreateOrganization(ctx, in.Company)
	if err != nil {
		return uuid.Nil, uuid.Nil, fmt.Errorf("creating organization: %w", err)
	}
	if _, err := q.CreateSite(ctx, sqlcdb.CreateSiteParams{OrgID: org.ID, Name: in.Site}); err != nil {
		return uuid.Nil, uuid.Nil, fmt.Errorf("creating site: %w", err)
	}
	u, err := q.CreateUser(ctx, sqlcdb.CreateUserParams{
		OrgID:        org.ID,
		SiteID:       nil, // the admin who signs up the company sees every site
		Name:         in.Name,
		Role:         RoleAdmin,
		Email:        &in.Email,
		PasswordHash: &in.PasswordHash,
	})
	if err != nil {
		return uuid.Nil, uuid.Nil, TranslateUserError(err)
	}

	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	return org.ID, u.ID, nil
}

// credentials is the minimum needed to check a login.
type credentials struct {
	UserID       uuid.UUID
	OrgID        uuid.UUID
	PasswordHash string
	Active       bool
	OrgActive    bool // false when the company is suspended
}

var errEmailNotFound = errors.New("email not registered")

func (r *Repo) Credentials(ctx context.Context, email string) (credentials, error) {
	row, err := r.q.GetCredentials(ctx, &email)
	if errors.Is(err, pgx.ErrNoRows) {
		return credentials{}, errEmailNotFound
	}
	if err != nil {
		return credentials{}, err
	}
	c := credentials{UserID: row.ID, OrgID: row.OrgID, Active: row.Active, OrgActive: row.OrgStatus == "active"}
	if row.PasswordHash != nil {
		c.PasswordHash = *row.PasswordHash
	}
	return c, nil
}

func (r *Repo) CreateSession(ctx context.Context, tokenHash []byte, orgID, userID uuid.UUID, expires time.Time, client Client) error {
	return r.q.CreateSession(ctx, sqlcdb.CreateSessionParams{
		TokenHash: tokenHash,
		OrgID:     orgID,
		UserID:    userID,
		ExpiresAt: expires,
		Ip:        text(client.IP, 64),
		UserAgent: text(client.UserAgent, 300),
	})
}

// text stores up to max bytes of an optional value (a user agent can be long).
func text(v string, max int) *string {
	if v == "" {
		return nil
	}
	if len(v) > max {
		v = strings.ToValidUTF8(v[:max], "")
	}
	return &v
}

var errInvalidSession = errors.New("invalid or expired session")

// Session returns the token's session and when it was last used.
func (r *Repo) Session(ctx context.Context, tokenHash []byte) (Session, time.Time, error) {
	row, err := r.q.GetSession(ctx, tokenHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, time.Time{}, errInvalidSession
	}
	if err != nil {
		return Session{}, time.Time{}, err
	}
	return Session{UserID: row.UserID, OrgID: row.OrgID, Role: row.Role, SiteID: row.SiteID}, row.LastSeenAt, nil
}

func (r *Repo) RenewSession(ctx context.Context, tokenHash []byte, idle, max time.Duration) (time.Time, error) {
	return r.q.RenewSession(ctx, sqlcdb.RenewSessionParams{TokenHash: tokenHash, IdleSeconds: idle.Seconds(), MaxSeconds: max.Seconds()})
}

func (r *Repo) DeleteUserSessions(ctx context.Context, orgID, userID uuid.UUID) error {
	return r.q.DeleteUserSessions(ctx, sqlcdb.DeleteUserSessionsParams{OrgID: orgID, UserID: userID})
}

// PasswordHash is the user's hash; "" for a user without a password.
func (r *Repo) PasswordHash(ctx context.Context, orgID, userID uuid.UUID) (string, error) {
	h, err := r.q.GetPasswordHash(ctx, sqlcdb.GetPasswordHashParams{OrgID: orgID, UserID: userID})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errInvalidSession
	}
	if err != nil || h == nil {
		return "", err
	}
	return *h, nil
}

// ChangePassword saves the new hash and deletes every other session of the
// user, in one transaction: there is no moment with the new password and the
// old sessions still open.
func (r *Repo) ChangePassword(ctx context.Context, orgID, userID uuid.UUID, hash string, keepToken []byte) error {
	return db.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)
		if err := q.SetPasswordHash(ctx, sqlcdb.SetPasswordHashParams{PasswordHash: &hash, OrgID: orgID, UserID: userID}); err != nil {
			return err
		}
		return q.DeleteOtherUserSessions(ctx, sqlcdb.DeleteOtherUserSessionsParams{OrgID: orgID, UserID: userID, KeepTokenHash: keepToken})
	})
}

// SupportAccess is until when the company allows Trazo's support; nil if not.
func (r *Repo) SupportAccess(ctx context.Context, orgID uuid.UUID) (*time.Time, error) {
	return r.q.GetSupportAccess(ctx, orgID)
}

func (r *Repo) SetSupportAccess(ctx context.Context, orgID uuid.UUID, until *time.Time) (*time.Time, error) {
	return r.q.SetSupportAccess(ctx, sqlcdb.SetSupportAccessParams{Until: until, OrgID: orgID})
}

func (r *Repo) LogEvent(ctx context.Context, orgID, userID *uuid.UUID, email *string, kind string, client Client) error {
	return r.q.InsertAuthEvent(ctx, sqlcdb.InsertAuthEventParams{
		OrgID: orgID, UserID: userID, Email: email, Kind: kind,
		Ip: text(client.IP, 64), UserAgent: text(client.UserAgent, 300),
	})
}

func (r *Repo) Events(ctx context.Context, orgID uuid.UUID, limit int32) ([]Event, error) {
	rows, err := r.q.ListAuthEvents(ctx, sqlcdb.ListAuthEventsParams{OrgID: &orgID, MaxRows: limit})
	if err != nil {
		return nil, err
	}
	out := make([]Event, 0, len(rows))
	for _, e := range rows {
		out = append(out, Event{ID: e.ID, Kind: e.Kind, Email: e.Email, IP: e.Ip, UserAgent: e.UserAgent, CreatedAt: e.CreatedAt, UserID: e.UserID, UserName: e.UserName})
	}
	return out, nil
}

func (r *Repo) DeleteSession(ctx context.Context, tokenHash []byte) error {
	return r.q.DeleteSession(ctx, tokenHash)
}

func (r *Repo) DeleteExpiredSessions(ctx context.Context) error {
	return r.q.DeleteExpiredSessions(ctx)
}

func (r *Repo) Profile(ctx context.Context, orgID, userID uuid.UUID) (Profile, error) {
	row, err := r.q.GetProfile(ctx, sqlcdb.GetProfileParams{OrgID: orgID, UserID: userID})
	if err != nil {
		return Profile{}, err
	}
	p := Profile{
		User:         ProfileUser{ID: row.ID, Name: row.Name, Email: row.Email, Role: row.Role, SiteID: row.SiteID},
		Organization: Ref{ID: row.OrgID, Name: row.OrgName},
	}
	if row.SiteID != nil && row.SiteName != nil {
		p.Site = &Ref{ID: *row.SiteID, Name: *row.SiteName}
	}
	return p, nil
}

// Errors when saving a user. They live here (and are exported) because both
// sign-up and the users module use them.
var (
	ErrEmailInUse     = errors.New("that email already has a Trazo account")
	ErrDuplicateBadge = errors.New("a user with that badge already exists")
	ErrSiteNotFound   = errors.New("the site does not exist")
)

// TranslateUserError turns Postgres errors from inserting a user into
// meaningful errors. The constraint names come from migrations 0002 and 0003.
func TranslateUserError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch {
		case pgErr.Code == "23505" && pgErr.ConstraintName == "users_email_unique":
			return ErrEmailInUse
		case pgErr.Code == "23505" && pgErr.ConstraintName == "users_org_id_badge_key":
			return ErrDuplicateBadge
		case pgErr.Code == "23503": // foreign key: the site is not from this organization
			return ErrSiteNotFound
		}
	}
	return err
}
