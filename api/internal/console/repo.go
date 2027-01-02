package console

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/platform/db"
	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
)

var errNotFound = errors.New("not found")

type Repo struct {
	pool *pgxpool.Pool
	q    *sqlcdb.Queries
}

func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool, q: sqlcdb.New(pool)}
}

func (r *Repo) Credentials(ctx context.Context, email string) (uuid.UUID, string, bool, error) {
	row, err := r.q.ConsoleCredentials(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, "", false, errNotFound
	}
	if err != nil {
		return uuid.Nil, "", false, err
	}
	return row.ID, row.PasswordHash, row.Active, nil
}

func (r *Repo) UpsertAdmin(ctx context.Context, name, email, hash string) error {
	_, err := r.q.UpsertPlatformAdmin(ctx, sqlcdb.UpsertPlatformAdminParams{Name: name, Email: email, PasswordHash: hash})
	return err
}

func (r *Repo) CreateSession(ctx context.Context, tokenHash []byte, adminID uuid.UUID, expires time.Time, client auth.Client) error {
	return r.q.CreateConsoleSession(ctx, sqlcdb.CreateConsoleSessionParams{
		TokenHash: tokenHash, AdminID: adminID, ExpiresAt: expires, Ip: optional(client.IP, 64), UserAgent: optional(client.UserAgent, 300),
	})
}

func (r *Repo) Session(ctx context.Context, tokenHash []byte) (Admin, time.Time, error) {
	row, err := r.q.GetConsoleSession(ctx, tokenHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return Admin{}, time.Time{}, ErrNoSession
	}
	if err != nil {
		return Admin{}, time.Time{}, err
	}
	return Admin{ID: row.ID, Name: row.Name, Email: row.Email}, row.LastSeenAt, nil
}

func (r *Repo) SessionAdmin(ctx context.Context, tokenHash []byte) (Admin, error) {
	a, _, err := r.Session(ctx, tokenHash)
	return a, err
}

func (r *Repo) RenewSession(ctx context.Context, tokenHash []byte, idle, max time.Duration) error {
	return r.q.RenewConsoleSession(ctx, sqlcdb.RenewConsoleSessionParams{TokenHash: tokenHash, IdleSeconds: idle.Seconds(), MaxSeconds: max.Seconds()})
}

func (r *Repo) DeleteSession(ctx context.Context, tokenHash []byte) error {
	return r.q.DeleteConsoleSession(ctx, tokenHash)
}

func (r *Repo) DeleteExpiredSessions(ctx context.Context) error {
	return r.q.DeleteExpiredConsoleSessions(ctx)
}

func (r *Repo) LogEvent(ctx context.Context, adminID *uuid.UUID, email *string, orgID *uuid.UUID, kind string, detail *string, ip string) error {
	return r.q.InsertConsoleEvent(ctx, sqlcdb.InsertConsoleEventParams{AdminID: adminID, Email: email, OrgID: orgID, Kind: kind, Detail: detail, Ip: optional(ip, 64)})
}

func (r *Repo) Events(ctx context.Context, limit int32) ([]Event, error) {
	rows, err := r.q.ListConsoleEvents(ctx, limit)
	if err != nil {
		return nil, err
	}
	out := make([]Event, 0, len(rows))
	for _, e := range rows {
		out = append(out, Event{ID: e.ID, Kind: e.Kind, Email: e.Email, Detail: e.Detail, IP: e.Ip, CreatedAt: e.CreatedAt, AdminName: e.AdminName, OrgName: e.OrgName, OrgID: e.OrgID})
	}
	return out, nil
}

func (r *Repo) Orgs(ctx context.Context) ([]Org, error) {
	rows, err := r.q.ListConsoleOrgs(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Org, 0, len(rows))
	for _, o := range rows {
		out = append(out, Org{ID: o.ID, Name: o.Name, Status: o.Status, Plan: o.Plan, CreatedAt: o.CreatedAt, SuspendedAt: o.SuspendedAt,
			SupportAccessUntil: current(o.SupportAccessUntil), Users: int(o.Users), Sites: int(o.Sites), LastUsedAt: never(o.LastUsedAt)})
	}
	return out, nil
}

func (r *Repo) Org(ctx context.Context, id uuid.UUID) (OrgDetail, error) {
	o, err := r.q.GetConsoleOrg(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return OrgDetail{}, ErrNotFound
	}
	if err != nil {
		return OrgDetail{}, err
	}
	d := OrgDetail{Org: Org{ID: o.ID, Name: o.Name, Status: o.Status, Plan: o.Plan, CreatedAt: o.CreatedAt, SuspendedAt: o.SuspendedAt,
		SupportAccessUntil: current(o.SupportAccessUntil), Users: int(o.Users), Sites: int(o.Sites), LastUsedAt: never(o.LastUsedAt)}}
	admins, err := r.q.ListConsoleOrgAdmins(ctx, id)
	if err != nil {
		return OrgDetail{}, err
	}
	d.Admins = make([]OrgAdmin, 0, len(admins))
	for _, a := range admins {
		d.Admins = append(d.Admins, OrgAdmin{ID: a.ID, Name: a.Name, Email: a.Email, Active: a.Active, LastSignIn: never(a.LastSignIn)})
	}
	sites, err := r.q.ListConsoleOrgSites(ctx, id)
	if err != nil {
		return OrgDetail{}, err
	}
	d.SitesList = make([]OrgSite, 0, len(sites))
	for _, s := range sites {
		d.SitesList = append(d.SitesList, OrgSite(s))
	}
	invs, err := r.q.ListConsoleOrgInvitations(ctx, id)
	if err != nil {
		return OrgDetail{}, err
	}
	d.Invitations = make([]OrgInvitation, 0, len(invs))
	for _, i := range invs {
		d.Invitations = append(d.Invitations, OrgInvitation(i))
	}
	return d, nil
}

// CreateOrg creates the company, its first site and the invitation of its
// first admin in one transaction: if the email already has an account,
// nothing is left half made.
func (r *Repo) CreateOrg(ctx context.Context, name, site, plan, adminEmail string, tokenHash []byte, expires time.Time) (uuid.UUID, error) {
	var orgID uuid.UUID
	err := db.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)
		var err error
		orgID, err = q.CreateConsoleOrg(ctx, sqlcdb.CreateConsoleOrgParams{Name: name, Plan: plan})
		if err != nil {
			return err
		}
		if _, err := q.CreateSite(ctx, sqlcdb.CreateSiteParams{OrgID: orgID, Name: site}); err != nil {
			return err
		}
		return invite(ctx, q, orgID, adminEmail, tokenHash, expires)
	})
	return orgID, err
}

func (r *Repo) InviteAdmin(ctx context.Context, orgID uuid.UUID, email string, tokenHash []byte, expires time.Time) error {
	return db.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)
		if _, err := q.GetConsoleOrg(ctx, orgID); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		return invite(ctx, q, orgID, email, tokenHash, expires)
	})
}

// invite stores an admin invitation, as the invitations module does.
func invite(ctx context.Context, q *sqlcdb.Queries, orgID uuid.UUID, email string, tokenHash []byte, expires time.Time) error {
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
	_, err = q.InsertInvitation(ctx, sqlcdb.InsertInvitationParams{
		OrgID: orgID, Email: email, Role: auth.RoleAdmin, TokenHash: tokenHash, ExpiresAt: expires,
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "invitations_one_pending" {
		return ErrPendingInvite
	}
	return err
}

// SetStatus changes the company's status. Suspending also closes every
// session of its people, in the same transaction.
func (r *Repo) SetStatus(ctx context.Context, orgID uuid.UUID, status string) error {
	return db.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)
		n, err := q.SetOrgStatus(ctx, sqlcdb.SetOrgStatusParams{Status: status, ID: orgID})
		if err != nil {
			return err
		}
		if n == 0 {
			if _, err := q.GetConsoleOrg(ctx, orgID); errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return ErrNoChange
		}
		if status == "suspended" {
			return q.DeleteOrgSessions(ctx, orgID)
		}
		return nil
	})
}

func (r *Repo) SetPlan(ctx context.Context, orgID uuid.UUID, plan string) error {
	n, err := r.q.SetOrgPlan(ctx, sqlcdb.SetOrgPlanParams{Plan: plan, ID: orgID})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// never turns the query's 'epoch' (never used) into null.
func never(t time.Time) *time.Time {
	if t.Unix() <= 0 {
		return nil
	}
	return &t
}

// current leaves out a support access that already ended.
func current(t *time.Time) *time.Time {
	if t == nil || t.Before(time.Now()) {
		return nil
	}
	return t
}

func optional(v string, max int) *string {
	if v == "" {
		return nil
	}
	if len(v) > max {
		v = strings.ToValidUTF8(v[:max], "")
	}
	return &v
}
