package invitations

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/platform/db"
	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
	"github.com/kev289/trazo/api/internal/sites"
)

type Repo struct {
	pool *pgxpool.Pool
	q    *sqlcdb.Queries
}

func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool, q: sqlcdb.New(pool)}
}

// Create checks that nobody has the email yet and stores the invitation.
func (r *Repo) Create(ctx context.Context, orgID, adminID uuid.UUID, email, role string, siteID *uuid.UUID, tokenHash []byte, expires time.Time) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)
		if siteID != nil {
			switch err := sites.CheckActive(ctx, q, orgID, *siteID); {
			case errors.Is(err, sites.ErrNotFound):
				return ErrSiteNotFound
			case errors.Is(err, sites.ErrInactive):
				return ErrSiteInactive
			case err != nil:
				return err
			}
		}
		taken, err := q.EmailHasUser(ctx, &email)
		if err != nil {
			return err
		}
		if taken {
			return auth.ErrEmailInUse
		}
		if err := q.ExpirePendingInvitation(ctx, email); err != nil {
			return err
		}
		id, err = q.InsertInvitation(ctx, sqlcdb.InsertInvitationParams{
			OrgID: orgID, Email: email, Role: role, SiteID: siteID, TokenHash: tokenHash, CreatedBy: &adminID, ExpiresAt: expires,
		})
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "invitations_one_pending" {
			return ErrPendingInvite
		}
		return err
	})
	return id, err
}

func (r *Repo) Get(ctx context.Context, orgID, id uuid.UUID) (Invitation, error) {
	row, err := r.q.GetInvitation(ctx, sqlcdb.GetInvitationParams{OrgID: orgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Invitation{}, ErrNotFound
	}
	if err != nil {
		return Invitation{}, err
	}
	return Invitation(row), nil
}

func (r *Repo) List(ctx context.Context, orgID uuid.UUID) ([]Invitation, error) {
	rows, err := r.q.ListPendingInvitations(ctx, orgID)
	if err != nil {
		return nil, err
	}
	out := make([]Invitation, 0, len(rows))
	for _, row := range rows {
		out = append(out, Invitation(row))
	}
	return out, nil
}

func (r *Repo) Revoke(ctx context.Context, orgID, id uuid.UUID) error {
	n, err := r.q.RevokeInvitation(ctx, sqlcdb.RevokeInvitationParams{OrgID: orgID, ID: id})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func usable(expires time.Time, accepted, revoked *time.Time) bool {
	return accepted == nil && revoked == nil && time.Now().Before(expires)
}

func (r *Repo) Preview(ctx context.Context, tokenHash []byte) (Preview, error) {
	row, err := r.q.InvitationByToken(ctx, tokenHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return Preview{}, ErrUnusable
	}
	if err != nil {
		return Preview{}, err
	}
	if !usable(row.ExpiresAt, row.AcceptedAt, row.RevokedAt) || row.OrgStatus != "active" {
		return Preview{}, ErrUnusable
	}
	return Preview{Company: row.OrgName, Email: row.Email, Role: row.Role, SiteName: row.SiteName}, nil
}

// Accept uses the invitation once: it locks it, creates the user and marks
// it accepted in one transaction, so two clicks on the link make one user.
func (r *Repo) Accept(ctx context.Context, tokenHash []byte, name, passwordHash string) (orgID, userID uuid.UUID, email string, err error) {
	err = db.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)
		inv, err := q.LockInvitationByToken(ctx, tokenHash)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrUnusable
		}
		if err != nil {
			return err
		}
		// A suspended company takes no one in.
		if !usable(inv.ExpiresAt, inv.AcceptedAt, inv.RevokedAt) || inv.OrgStatus != "active" {
			return ErrUnusable
		}
		if inv.SiteID != nil {
			switch err := sites.CheckActive(ctx, q, inv.OrgID, *inv.SiteID); {
			case errors.Is(err, sites.ErrNotFound), errors.Is(err, sites.ErrInactive):
				return ErrSiteInactive
			case err != nil:
				return err
			}
		}
		u, err := q.CreateUser(ctx, sqlcdb.CreateUserParams{
			OrgID: inv.OrgID, SiteID: inv.SiteID, Name: name, Role: inv.Role, Email: &inv.Email, PasswordHash: &passwordHash,
		})
		if err != nil {
			return auth.TranslateUserError(err)
		}
		if err := q.MarkInvitationAccepted(ctx, sqlcdb.MarkInvitationAcceptedParams{UserID: &u.ID, ID: inv.ID}); err != nil {
			return err
		}
		orgID, userID, email = inv.OrgID, u.ID, inv.Email
		return nil
	})
	return orgID, userID, email, err
}
