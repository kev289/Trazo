// Data access for the users module.
package users

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
)

// Repo saves and reads users. It receives the pool because deactivating uses a
// transaction (user + their sessions).
type Repo struct {
	pool *pgxpool.Pool
	q    *sqlcdb.Queries
}

func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool, q: sqlcdb.New(pool)}
}

// newUser is the already validated input, with the hash instead of the password.
type newUser struct {
	Name         string
	Email        *string
	PasswordHash *string
	Role         string
	SiteID       *uuid.UUID
	Badge        *string
}

func (r *Repo) Create(ctx context.Context, orgID uuid.UUID, in newUser) (User, error) {
	row, err := r.q.CreateUser(ctx, sqlcdb.CreateUserParams{
		OrgID:        orgID,
		SiteID:       in.SiteID,
		Name:         in.Name,
		Badge:        in.Badge,
		Role:         in.Role,
		Email:        in.Email,
		PasswordHash: in.PasswordHash,
	})
	if err != nil {
		return User{}, auth.TranslateUserError(err)
	}
	return User(row), nil
}

func (r *Repo) List(ctx context.Context, orgID uuid.UUID) ([]User, error) {
	rows, err := r.q.ListUsers(ctx, orgID)
	if err != nil {
		return nil, err
	}
	users := make([]User, 0, len(rows))
	for _, row := range rows {
		users = append(users, User(row))
	}
	return users, nil
}

// Deactivate marks the user as inactive and deletes all their sessions, in one
// transaction. That way, if an operator leaves the company, they are locked
// out at once and not when their session expires.
func (r *Repo) Deactivate(ctx context.Context, orgID, id uuid.UUID) (User, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback(ctx)
	q := r.q.WithTx(tx)

	// The WHERE carries org_id: an admin of company A who sends the id of a
	// user of company B gets "not found", just like a made-up id.
	row, err := q.DeactivateUser(ctx, sqlcdb.DeactivateUserParams{OrgID: orgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	if err := q.DeleteUserSessions(ctx, sqlcdb.DeleteUserSessionsParams{OrgID: orgID, UserID: id}); err != nil {
		return User{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return User{}, err
	}
	return User(row), nil
}
