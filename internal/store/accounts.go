package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/darkn3rd/open-vagrant-registry/internal/db"
)

// Organization roles, most to least privileged.
const (
	RoleOwner       = "owner"
	RoleAdmin       = "admin"
	RoleContributor = "contributor"
	RoleViewer      = "viewer"
)

var roleRank = map[string]int{RoleViewer: 1, RoleContributor: 2, RoleAdmin: 3, RoleOwner: 4}

func ValidRole(r string) bool { return roleRank[r] > 0 }

// RoleAtLeast reports whether have grants at least want.
func RoleAtLeast(have, want string) bool {
	return roleRank[have] >= roleRank[want] && roleRank[want] > 0
}

type Organization struct {
	ID        string
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

func scanOrg(sc scanner) (*Organization, error) {
	var o Organization
	var c, u db.Time
	if err := sc.Scan(&o.ID, &o.Name, &c, &u); err != nil {
		return nil, mapErr(err)
	}
	o.CreatedAt, o.UpdatedAt = c.Time, u.Time
	return &o, nil
}

func (s *Store) CreateOrganization(ctx context.Context, name string) (*Organization, error) {
	now := db.Now()
	o := &Organization{ID: newID(), Name: name, CreatedAt: now.Time, UpdatedAt: now.Time}
	_, err := s.db.Exec(ctx, `INSERT INTO organizations (id, name, created_at, updated_at) VALUES (?,?,?,?)`, o.ID, o.Name, now, now)
	return o, mapErr(err)
}

func (s *Store) GetOrganization(ctx context.Context, id string) (*Organization, error) {
	return scanOrg(s.db.QueryRow(ctx, `SELECT id, name, created_at, updated_at FROM organizations WHERE id = ?`, id))
}

func (s *Store) GetOrganizationByName(ctx context.Context, name string) (*Organization, error) {
	return scanOrg(s.db.QueryRow(ctx, `SELECT id, name, created_at, updated_at FROM organizations WHERE name = ?`, name))
}

// OrgWithRole is an organization together with the caller's role in it.
type OrgWithRole struct {
	*Organization
	Role string
}

func (s *Store) ListUserOrganizations(ctx context.Context, userID string) ([]*OrgWithRole, error) {
	rows, err := s.db.Query(ctx, `SELECT o.id, o.name, o.created_at, o.updated_at, m.role FROM organizations o JOIN memberships m ON m.organization_id = o.id WHERE m.user_id = ? ORDER BY o.name`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*OrgWithRole
	for rows.Next() {
		var o Organization
		var c, u db.Time
		var role string
		if err := rows.Scan(&o.ID, &o.Name, &c, &u, &role); err != nil {
			return nil, err
		}
		o.CreatedAt, o.UpdatedAt = c.Time, u.Time
		out = append(out, &OrgWithRole{Organization: &o, Role: role})
	}
	return out, rows.Err()
}

type Project struct {
	ID             string
	OrganizationID string
	Name           string
	Description    string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

const projectCols = `id, organization_id, name, description, created_at, updated_at`

func scanProject(sc scanner) (*Project, error) {
	var p Project
	var c, u db.Time
	if err := sc.Scan(&p.ID, &p.OrganizationID, &p.Name, &p.Description, &c, &u); err != nil {
		return nil, mapErr(err)
	}
	p.CreatedAt, p.UpdatedAt = c.Time, u.Time
	return &p, nil
}

func (s *Store) CreateProject(ctx context.Context, orgID, name, description string) (*Project, error) {
	now := db.Now()
	p := &Project{ID: newID(), OrganizationID: orgID, Name: name, Description: description, CreatedAt: now.Time, UpdatedAt: now.Time}
	_, err := s.db.Exec(ctx, `INSERT INTO projects (`+projectCols+`) VALUES (?,?,?,?,?,?)`, p.ID, orgID, name, description, now, now)
	return p, mapErr(err)
}

func (s *Store) GetProject(ctx context.Context, id string) (*Project, error) {
	return scanProject(s.db.QueryRow(ctx, `SELECT `+projectCols+` FROM projects WHERE id = ?`, id))
}

func (s *Store) GetProjectByName(ctx context.Context, orgID, name string) (*Project, error) {
	return scanProject(s.db.QueryRow(ctx, `SELECT `+projectCols+` FROM projects WHERE organization_id = ? AND name = ?`, orgID, name))
}

func (s *Store) ListProjects(ctx context.Context, orgID string) ([]*Project, error) {
	rows, err := s.db.Query(ctx, `SELECT `+projectCols+` FROM projects WHERE organization_id = ? ORDER BY name`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Project
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) DeleteProject(ctx context.Context, id string) error {
	return affectedOrNotFound(s.db.Exec(ctx, `DELETE FROM projects WHERE id = ?`, id))
}

type User struct {
	ID        string
	Issuer    string
	Subject   string
	Email     string
	Name      string
	CreatedAt time.Time
}

func scanUser(sc scanner) (*User, error) {
	var u User
	var c db.Time
	if err := sc.Scan(&u.ID, &u.Issuer, &u.Subject, &u.Email, &u.Name, &c); err != nil {
		return nil, mapErr(err)
	}
	u.CreatedAt = c.Time
	return &u, nil
}

// UpsertUser records an OIDC identity, refreshing its email and name.
// created is true the first time this identity is seen.
func (s *Store) UpsertUser(ctx context.Context, issuer, subject, email, name string) (u *User, created bool, err error) {
	u, err = s.userByIdentity(ctx, issuer, subject)
	now := db.Now()
	if err == ErrNotFound {
		u = &User{ID: newID(), Issuer: issuer, Subject: subject, Email: email, Name: name, CreatedAt: now.Time}
		_, err = s.db.Exec(ctx, `INSERT INTO users (id, issuer, subject, email, name, created_at, updated_at) VALUES (?,?,?,?,?,?,?)`,
			u.ID, issuer, subject, email, name, now, now)
		return u, err == nil, mapErr(err)
	}
	if err != nil {
		return nil, false, err
	}
	if u.Email != email || u.Name != name {
		u.Email, u.Name = email, name
		_, err = s.db.Exec(ctx, `UPDATE users SET email = ?, name = ?, updated_at = ? WHERE id = ?`, email, name, now, u.ID)
	}
	return u, false, err
}

func (s *Store) userByIdentity(ctx context.Context, issuer, subject string) (*User, error) {
	return scanUser(s.db.QueryRow(ctx, `SELECT id, issuer, subject, email, name, created_at FROM users WHERE issuer = ? AND subject = ?`, issuer, subject))
}

func (s *Store) GetUser(ctx context.Context, id string) (*User, error) {
	return scanUser(s.db.QueryRow(ctx, `SELECT id, issuer, subject, email, name, created_at FROM users WHERE id = ?`, id))
}

func (s *Store) GetUserByEmail(ctx context.Context, email string) (*User, error) {
	return scanUser(s.db.QueryRow(ctx, `SELECT id, issuer, subject, email, name, created_at FROM users WHERE LOWER(email) = ?`, strings.ToLower(email)))
}

func (s *Store) CountMemberships(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRow(ctx, `SELECT COUNT(*) FROM memberships`).Scan(&n)
	return n, err
}

func (s *Store) SetMembership(ctx context.Context, orgID, userID, role string) error {
	_, err := s.db.Exec(ctx, `INSERT INTO memberships (organization_id, user_id, role, created_at) VALUES (?,?,?,?)
		ON CONFLICT (organization_id, user_id) DO UPDATE SET role = excluded.role`, orgID, userID, role, db.Now())
	return mapErr(err)
}

func (s *Store) RemoveMembership(ctx context.Context, orgID, userID string) error {
	return affectedOrNotFound(s.db.Exec(ctx, `DELETE FROM memberships WHERE organization_id = ? AND user_id = ?`, orgID, userID))
}

// MembershipRole returns "" when the user is not a member.
func (s *Store) MembershipRole(ctx context.Context, orgID, userID string) (string, error) {
	var role string
	err := s.db.QueryRow(ctx, `SELECT role FROM memberships WHERE organization_id = ? AND user_id = ?`, orgID, userID).Scan(&role)
	if err = mapErr(err); err == ErrNotFound {
		return "", nil
	}
	return role, err
}

type Member struct {
	User *User
	Role string
}

func (s *Store) ListMembers(ctx context.Context, orgID string) ([]*Member, error) {
	rows, err := s.db.Query(ctx, `SELECT u.id, u.issuer, u.subject, u.email, u.name, u.created_at, m.role FROM users u JOIN memberships m ON m.user_id = u.id WHERE m.organization_id = ? ORDER BY u.email`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Member
	for rows.Next() {
		var u User
		var c db.Time
		var role string
		if err := rows.Scan(&u.ID, &u.Issuer, &u.Subject, &u.Email, &u.Name, &c, &role); err != nil {
			return nil, err
		}
		u.CreatedAt = c.Time
		out = append(out, &Member{User: &u, Role: role})
	}
	return out, rows.Err()
}

type ServicePrincipal struct {
	ID             string
	OrganizationID string
	ProjectID      string // empty: organization-wide
	Name           string
	Role           string
	CreatedAt      time.Time
}

const spCols = `id, organization_id, COALESCE(project_id, ''), name, role, created_at`

func scanSP(sc scanner) (*ServicePrincipal, error) {
	var sp ServicePrincipal
	var c db.Time
	if err := sc.Scan(&sp.ID, &sp.OrganizationID, &sp.ProjectID, &sp.Name, &sp.Role, &c); err != nil {
		return nil, mapErr(err)
	}
	sp.CreatedAt = c.Time
	return &sp, nil
}

func (s *Store) CreateServicePrincipal(ctx context.Context, sp *ServicePrincipal) error {
	now := db.Now()
	sp.ID, sp.CreatedAt = newID(), now.Time
	var proj any
	if sp.ProjectID != "" {
		proj = sp.ProjectID
	}
	_, err := s.db.Exec(ctx, `INSERT INTO service_principals (id, organization_id, project_id, name, role, created_at) VALUES (?,?,?,?,?,?)`,
		sp.ID, sp.OrganizationID, proj, sp.Name, sp.Role, now)
	return mapErr(err)
}

func (s *Store) GetServicePrincipal(ctx context.Context, id string) (*ServicePrincipal, error) {
	return scanSP(s.db.QueryRow(ctx, `SELECT `+spCols+` FROM service_principals WHERE id = ?`, id))
}

func (s *Store) ListServicePrincipals(ctx context.Context, orgID string) ([]*ServicePrincipal, error) {
	rows, err := s.db.Query(ctx, `SELECT `+spCols+` FROM service_principals WHERE organization_id = ? ORDER BY name`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*ServicePrincipal
	for rows.Next() {
		sp, err := scanSP(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sp)
	}
	return out, rows.Err()
}

func (s *Store) DeleteServicePrincipal(ctx context.Context, id string) error {
	return affectedOrNotFound(s.db.Exec(ctx, `DELETE FROM service_principals WHERE id = ?`, id))
}

type ServicePrincipalKey struct {
	ID                 string
	ServicePrincipalID string
	ClientID           string
	CreatedAt          time.Time
}

// CreateServicePrincipalKey returns the key and its client secret. The
// secret is only stored as a bcrypt hash and cannot be shown again.
func (s *Store) CreateServicePrincipalKey(ctx context.Context, spID string) (*ServicePrincipalKey, string, error) {
	now := db.Now()
	k := &ServicePrincipalKey{ID: newID(), ServicePrincipalID: spID, ClientID: randomToken(15), CreatedAt: now.Time}
	secret := randomToken(36)
	hash, err := bcrypt.GenerateFromPassword([]byte(secret), bcrypt.DefaultCost)
	if err != nil {
		return nil, "", err
	}
	_, err = s.db.Exec(ctx, `INSERT INTO service_principal_keys (id, service_principal_id, client_id, secret_hash, created_at) VALUES (?,?,?,?,?)`,
		k.ID, spID, k.ClientID, string(hash), now)
	return k, secret, mapErr(err)
}

func (s *Store) ListServicePrincipalKeys(ctx context.Context, spID string) ([]*ServicePrincipalKey, error) {
	rows, err := s.db.Query(ctx, `SELECT id, service_principal_id, client_id, created_at FROM service_principal_keys WHERE service_principal_id = ? ORDER BY created_at`, spID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*ServicePrincipalKey
	for rows.Next() {
		var k ServicePrincipalKey
		var c db.Time
		if err := rows.Scan(&k.ID, &k.ServicePrincipalID, &k.ClientID, &c); err != nil {
			return nil, err
		}
		k.CreatedAt = c.Time
		out = append(out, &k)
	}
	return out, rows.Err()
}

func (s *Store) DeleteServicePrincipalKey(ctx context.Context, spID, keyID string) error {
	return affectedOrNotFound(s.db.Exec(ctx, `DELETE FROM service_principal_keys WHERE service_principal_id = ? AND id = ?`, spID, keyID))
}

// VerifyClientCredentials returns the service principal owning clientID when
// secret matches.
func (s *Store) VerifyClientCredentials(ctx context.Context, clientID, secret string) (*ServicePrincipal, error) {
	var spID, hash string
	err := s.db.QueryRow(ctx, `SELECT service_principal_id, secret_hash FROM service_principal_keys WHERE client_id = ?`, clientID).Scan(&spID, &hash)
	if err != nil {
		return nil, mapErr(err)
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(secret)) != nil {
		return nil, ErrNotFound
	}
	return s.GetServicePrincipal(ctx, spID)
}

const (
	TokenSession = "session"
	TokenAccess  = "access"
)

// Token is a stored session or access token. Exactly one of UserID and
// ServicePrincipalID is set.
type Token struct {
	ID                 string
	Kind               string
	UserID             string
	ServicePrincipalID string
	ExpiresAt          time.Time
}

// CreateToken returns the raw token; only its SHA-256 is stored.
func (s *Store) CreateToken(ctx context.Context, kind, userID, spID string, ttl time.Duration) (string, *Token, error) {
	raw := randomToken(32)
	now := db.Now()
	t := &Token{ID: newID(), Kind: kind, UserID: userID, ServicePrincipalID: spID, ExpiresAt: now.Add(ttl)}
	_, err := s.db.Exec(ctx, `INSERT INTO access_tokens (id, token_hash, kind, user_id, service_principal_id, expires_at, created_at) VALUES (?,?,?,?,?,?,?)`,
		t.ID, hashToken(raw), kind, nullable(userID), nullable(spID), db.Time{Time: t.ExpiresAt}, now)
	return raw, t, mapErr(err)
}

// LookupToken returns ErrNotFound for unknown or expired tokens.
func (s *Store) LookupToken(ctx context.Context, raw string) (*Token, error) {
	var t Token
	var exp db.Time
	err := s.db.QueryRow(ctx, `SELECT id, kind, COALESCE(user_id, ''), COALESCE(service_principal_id, ''), expires_at FROM access_tokens WHERE token_hash = ? AND expires_at > ?`,
		hashToken(raw), db.Now()).Scan(&t.ID, &t.Kind, &t.UserID, &t.ServicePrincipalID, &exp)
	if err != nil {
		return nil, mapErr(err)
	}
	t.ExpiresAt = exp.Time
	return &t, nil
}

func (s *Store) DeleteToken(ctx context.Context, raw string) error {
	_, err := s.db.Exec(ctx, `DELETE FROM access_tokens WHERE token_hash = ?`, hashToken(raw))
	return err
}

func (s *Store) PurgeExpiredTokens(ctx context.Context) error {
	_, err := s.db.Exec(ctx, `DELETE FROM access_tokens WHERE expires_at <= ?`, db.Now())
	return err
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func hashToken(raw string) string {
	h := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(h[:])
}

func randomToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
