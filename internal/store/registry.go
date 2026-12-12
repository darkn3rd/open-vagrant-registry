package store

import (
	"context"
	"time"

	"github.com/darkn3rd/open-vagrant-registry/internal/db"
)

type Registry struct {
	ID             string
	Name           string
	OrganizationID string
	ProjectID      string
	RegionProvider string
	RegionRegion   string
	Description    string
	Activated      bool
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

const registryCols = `id, name, organization_id, project_id, region_provider, region_region, description, activated, created_at, updated_at`

func scanRegistry(sc scanner) (*Registry, error) {
	var r Registry
	var c, u db.Time
	err := sc.Scan(&r.ID, &r.Name, &r.OrganizationID, &r.ProjectID, &r.RegionProvider, &r.RegionRegion, &r.Description, &r.Activated, &c, &u)
	if err != nil {
		return nil, mapErr(err)
	}
	r.CreatedAt, r.UpdatedAt = c.Time, u.Time
	return &r, nil
}

func (s *Store) CreateRegistry(ctx context.Context, r *Registry) error {
	now := db.Now()
	r.ID = newID()
	r.Activated = true
	r.CreatedAt, r.UpdatedAt = now.Time, now.Time
	_, err := s.db.Exec(ctx, `INSERT INTO registries (`+registryCols+`) VALUES (?,?,?,?,?,?,?,?,?,?)`,
		r.ID, r.Name, r.OrganizationID, r.ProjectID, r.RegionProvider, r.RegionRegion, r.Description, r.Activated, now, now)
	return mapErr(err)
}

func (s *Store) GetRegistry(ctx context.Context, name string) (*Registry, error) {
	return scanRegistry(s.db.QueryRow(ctx, `SELECT `+registryCols+` FROM registries WHERE name = ?`, name))
}

func (s *Store) GetRegistryByID(ctx context.Context, id string) (*Registry, error) {
	return scanRegistry(s.db.QueryRow(ctx, `SELECT `+registryCols+` FROM registries WHERE id = ?`, id))
}

// ListRegistries filters by organization and, when projectID is set, project.
func (s *Store) ListRegistries(ctx context.Context, orgID, projectID string, p Page) ([]*Registry, bool, error) {
	q := `SELECT ` + registryCols + ` FROM registries WHERE organization_id = ?`
	args := []any{orgID}
	if projectID != "" {
		q += ` AND project_id = ?`
		args = append(args, projectID)
	}
	lim, largs := p.sql()
	rows, err := s.db.Query(ctx, q+` ORDER BY name`+lim, append(args, largs...)...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var out []*Registry
	for rows.Next() {
		r, err := scanRegistry(rows)
		if err != nil {
			return nil, false, err
		}
		out = append(out, r)
	}
	out, more := trim(out, p)
	return out, more, rows.Err()
}

func (s *Store) UpdateRegistry(ctx context.Context, r *Registry) error {
	now := db.Now()
	r.UpdatedAt = now.Time
	return affectedOrNotFound(s.db.Exec(ctx, `UPDATE registries SET description = ?, activated = ?, updated_at = ? WHERE id = ?`,
		r.Description, r.Activated, now, r.ID))
}

func (s *Store) DeleteRegistry(ctx context.Context, id string) error {
	return affectedOrNotFound(s.db.Exec(ctx, `DELETE FROM registries WHERE id = ?`, id))
}

type Box struct {
	ID               string
	RegistryID       string
	RegistryName     string
	Name             string
	ShortDescription string
	Description      string
	IsPrivate        bool
	Downloads        int64
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

const boxCols = `b.id, b.registry_id, r.name, b.name, b.short_description, b.description, b.is_private, b.downloads, b.created_at, b.updated_at`
const boxFrom = ` FROM boxes b JOIN registries r ON r.id = b.registry_id`

func scanBox(sc scanner) (*Box, error) {
	var b Box
	var c, u db.Time
	err := sc.Scan(&b.ID, &b.RegistryID, &b.RegistryName, &b.Name, &b.ShortDescription, &b.Description, &b.IsPrivate, &b.Downloads, &c, &u)
	if err != nil {
		return nil, mapErr(err)
	}
	b.CreatedAt, b.UpdatedAt = c.Time, u.Time
	return &b, nil
}

func (s *Store) CreateBox(ctx context.Context, b *Box) error {
	now := db.Now()
	b.ID = newID()
	b.CreatedAt, b.UpdatedAt = now.Time, now.Time
	_, err := s.db.Exec(ctx, `INSERT INTO boxes (id, registry_id, name, short_description, description, is_private, downloads, created_at, updated_at) VALUES (?,?,?,?,?,?,0,?,?)`,
		b.ID, b.RegistryID, b.Name, b.ShortDescription, b.Description, b.IsPrivate, now, now)
	return mapErr(err)
}

func (s *Store) GetBox(ctx context.Context, registryID, name string) (*Box, error) {
	return scanBox(s.db.QueryRow(ctx, `SELECT `+boxCols+boxFrom+` WHERE b.registry_id = ? AND b.name = ?`, registryID, name))
}

func (s *Store) ListBoxes(ctx context.Context, registryID string, p Page) ([]*Box, bool, error) {
	lim, largs := p.sql()
	rows, err := s.db.Query(ctx, `SELECT `+boxCols+boxFrom+` WHERE b.registry_id = ? ORDER BY b.name`+lim, append([]any{registryID}, largs...)...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var out []*Box
	for rows.Next() {
		b, err := scanBox(rows)
		if err != nil {
			return nil, false, err
		}
		out = append(out, b)
	}
	out, more := trim(out, p)
	return out, more, rows.Err()
}

func (s *Store) UpdateBox(ctx context.Context, b *Box) error {
	now := db.Now()
	b.UpdatedAt = now.Time
	return affectedOrNotFound(s.db.Exec(ctx, `UPDATE boxes SET short_description = ?, description = ?, is_private = ?, updated_at = ? WHERE id = ?`,
		b.ShortDescription, b.Description, b.IsPrivate, now, b.ID))
}

func (s *Store) DeleteBox(ctx context.Context, id string) error {
	return affectedOrNotFound(s.db.Exec(ctx, `DELETE FROM boxes WHERE id = ?`, id))
}

func (s *Store) IncrementDownloads(ctx context.Context, boxID string) error {
	_, err := s.db.Exec(ctx, `UPDATE boxes SET downloads = downloads + 1 WHERE id = ?`, boxID)
	return err
}

// Version states, as named by the HCP API.
const (
	VersionUnreleased = "UNRELEASED"
	VersionActive     = "ACTIVE"
	VersionRevoked    = "REVOKED"
)

type Version struct {
	ID          string
	BoxID       string
	Name        string
	State       string
	Description string
	ReleasedAt  *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

const versionCols = `id, box_id, name, state, description, released_at, created_at, updated_at`

func scanVersion(sc scanner) (*Version, error) {
	var v Version
	var r, c, u db.Time
	if err := sc.Scan(&v.ID, &v.BoxID, &v.Name, &v.State, &v.Description, &r, &c, &u); err != nil {
		return nil, mapErr(err)
	}
	v.ReleasedAt, v.CreatedAt, v.UpdatedAt = ptrTime(r), c.Time, u.Time
	return &v, nil
}

func (s *Store) CreateVersion(ctx context.Context, v *Version) error {
	now := db.Now()
	v.ID = newID()
	v.State = VersionUnreleased
	v.CreatedAt, v.UpdatedAt = now.Time, now.Time
	_, err := s.db.Exec(ctx, `INSERT INTO versions (id, box_id, name, state, description, created_at, updated_at) VALUES (?,?,?,?,?,?,?)`,
		v.ID, v.BoxID, v.Name, v.State, v.Description, now, now)
	if err == nil {
		s.touchBox(ctx, v.BoxID)
	}
	return mapErr(err)
}

func (s *Store) GetVersion(ctx context.Context, boxID, name string) (*Version, error) {
	return scanVersion(s.db.QueryRow(ctx, `SELECT `+versionCols+` FROM versions WHERE box_id = ? AND name = ?`, boxID, name))
}

// ListVersions returns newest first.
func (s *Store) ListVersions(ctx context.Context, boxID string, p Page) ([]*Version, bool, error) {
	lim, largs := p.sql()
	rows, err := s.db.Query(ctx, `SELECT `+versionCols+` FROM versions WHERE box_id = ? ORDER BY created_at DESC, name DESC`+lim, append([]any{boxID}, largs...)...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var out []*Version
	for rows.Next() {
		v, err := scanVersion(rows)
		if err != nil {
			return nil, false, err
		}
		out = append(out, v)
	}
	out, more := trim(out, p)
	return out, more, rows.Err()
}

// UpdateVersion renames and/or changes the description.
func (s *Store) UpdateVersion(ctx context.Context, v *Version) error {
	now := db.Now()
	v.UpdatedAt = now.Time
	return affectedOrNotFound(s.db.Exec(ctx, `UPDATE versions SET name = ?, description = ?, updated_at = ? WHERE id = ?`,
		v.Name, v.Description, now, v.ID))
}

func (s *Store) SetVersionState(ctx context.Context, v *Version, state string) error {
	now := db.Now()
	var released any
	if state == VersionActive {
		released = now
		t := now.Time
		v.ReleasedAt = &t
	} else if v.ReleasedAt != nil {
		released = db.Time{Time: *v.ReleasedAt}
	}
	v.State, v.UpdatedAt = state, now.Time
	err := affectedOrNotFound(s.db.Exec(ctx, `UPDATE versions SET state = ?, released_at = ?, updated_at = ? WHERE id = ?`,
		state, released, now, v.ID))
	if err == nil {
		s.touchBox(ctx, v.BoxID)
	}
	return err
}

func (s *Store) DeleteVersion(ctx context.Context, id string) error {
	return affectedOrNotFound(s.db.Exec(ctx, `DELETE FROM versions WHERE id = ?`, id))
}

func (s *Store) touchBox(ctx context.Context, boxID string) {
	s.db.Exec(ctx, `UPDATE boxes SET updated_at = ? WHERE id = ?`, db.Now(), boxID)
}

type Provider struct {
	ID        string
	VersionID string
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

const providerCols = `id, version_id, name, created_at, updated_at`

func scanProvider(sc scanner) (*Provider, error) {
	var p Provider
	var c, u db.Time
	if err := sc.Scan(&p.ID, &p.VersionID, &p.Name, &c, &u); err != nil {
		return nil, mapErr(err)
	}
	p.CreatedAt, p.UpdatedAt = c.Time, u.Time
	return &p, nil
}

func (s *Store) CreateProvider(ctx context.Context, p *Provider) error {
	now := db.Now()
	p.ID = newID()
	p.CreatedAt, p.UpdatedAt = now.Time, now.Time
	_, err := s.db.Exec(ctx, `INSERT INTO providers (`+providerCols+`) VALUES (?,?,?,?,?)`, p.ID, p.VersionID, p.Name, now, now)
	return mapErr(err)
}

func (s *Store) GetProvider(ctx context.Context, versionID, name string) (*Provider, error) {
	return scanProvider(s.db.QueryRow(ctx, `SELECT `+providerCols+` FROM providers WHERE version_id = ? AND name = ?`, versionID, name))
}

func (s *Store) ListProviders(ctx context.Context, versionID string, p Page) ([]*Provider, bool, error) {
	lim, largs := p.sql()
	rows, err := s.db.Query(ctx, `SELECT `+providerCols+` FROM providers WHERE version_id = ? ORDER BY name`+lim, append([]any{versionID}, largs...)...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var out []*Provider
	for rows.Next() {
		pr, err := scanProvider(rows)
		if err != nil {
			return nil, false, err
		}
		out = append(out, pr)
	}
	out, more := trim(out, p)
	return out, more, rows.Err()
}

func (s *Store) UpdateProvider(ctx context.Context, p *Provider) error {
	now := db.Now()
	p.UpdatedAt = now.Time
	return affectedOrNotFound(s.db.Exec(ctx, `UPDATE providers SET name = ?, updated_at = ? WHERE id = ?`, p.Name, now, p.ID))
}

func (s *Store) DeleteProvider(ctx context.Context, id string) error {
	return affectedOrNotFound(s.db.Exec(ctx, `DELETE FROM providers WHERE id = ?`, id))
}

type Architecture struct {
	ID            string
	ProviderID    string
	Type          string
	Default       bool
	DownloadURL   string
	Checksum      string
	ChecksumType  string
	Size          int64
	ObjectKey     string
	PendingObject string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// Hosted reports whether the box file lives in this registry's storage.
func (a *Architecture) Hosted() bool { return a.ObjectKey != "" }

const archCols = `id, provider_id, architecture_type, is_default, download_url, checksum, checksum_type, size, object_key, pending_object, created_at, updated_at`

func scanArch(sc scanner) (*Architecture, error) {
	var a Architecture
	var c, u db.Time
	if err := sc.Scan(&a.ID, &a.ProviderID, &a.Type, &a.Default, &a.DownloadURL, &a.Checksum, &a.ChecksumType, &a.Size, &a.ObjectKey, &a.PendingObject, &c, &u); err != nil {
		return nil, mapErr(err)
	}
	a.CreatedAt, a.UpdatedAt = c.Time, u.Time
	return &a, nil
}

// CreateArchitecture makes the first architecture of a provider its default,
// and clears the flag on siblings when a new default is created.
func (s *Store) CreateArchitecture(ctx context.Context, a *Architecture) error {
	now := db.Now()
	a.ID = newID()
	a.CreatedAt, a.UpdatedAt = now.Time, now.Time
	return s.db.InTx(ctx, func(tx *db.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM architectures WHERE provider_id = ?`, a.ProviderID).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			a.Default = true
		}
		if a.Default {
			if _, err := tx.Exec(ctx, `UPDATE architectures SET is_default = ? WHERE provider_id = ?`, false, a.ProviderID); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `INSERT INTO architectures (`+archCols+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
			a.ID, a.ProviderID, a.Type, a.Default, a.DownloadURL, a.Checksum, a.ChecksumType, a.Size, a.ObjectKey, a.PendingObject, now, now)
		return mapErr(err)
	})
}

func (s *Store) GetArchitecture(ctx context.Context, providerID, typ string) (*Architecture, error) {
	return scanArch(s.db.QueryRow(ctx, `SELECT `+archCols+` FROM architectures WHERE provider_id = ? AND architecture_type = ?`, providerID, typ))
}

func (s *Store) GetArchitectureByID(ctx context.Context, id string) (*Architecture, error) {
	return scanArch(s.db.QueryRow(ctx, `SELECT `+archCols+` FROM architectures WHERE id = ?`, id))
}

func (s *Store) ListArchitectures(ctx context.Context, providerID string, p Page) ([]*Architecture, bool, error) {
	lim, largs := p.sql()
	rows, err := s.db.Query(ctx, `SELECT `+archCols+` FROM architectures WHERE provider_id = ? ORDER BY architecture_type`+lim, append([]any{providerID}, largs...)...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var out []*Architecture
	for rows.Next() {
		a, err := scanArch(rows)
		if err != nil {
			return nil, false, err
		}
		out = append(out, a)
	}
	out, more := trim(out, p)
	return out, more, rows.Err()
}

func (s *Store) UpdateArchitecture(ctx context.Context, a *Architecture) error {
	now := db.Now()
	a.UpdatedAt = now.Time
	return s.db.InTx(ctx, func(tx *db.Tx) error {
		if a.Default {
			if _, err := tx.Exec(ctx, `UPDATE architectures SET is_default = ? WHERE provider_id = ? AND id <> ?`, false, a.ProviderID, a.ID); err != nil {
				return err
			}
		}
		return affectedOrNotFound(tx.Exec(ctx, `UPDATE architectures SET architecture_type = ?, is_default = ?, download_url = ?, checksum = ?, checksum_type = ?, size = ?, object_key = ?, pending_object = ?, updated_at = ? WHERE id = ?`,
			a.Type, a.Default, a.DownloadURL, a.Checksum, a.ChecksumType, a.Size, a.ObjectKey, a.PendingObject, now, a.ID))
	})
}

func (s *Store) DeleteArchitecture(ctx context.Context, id string) error {
	return affectedOrNotFound(s.db.Exec(ctx, `DELETE FROM architectures WHERE id = ?`, id))
}
