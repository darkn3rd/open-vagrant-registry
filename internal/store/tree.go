package store

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/darkn3rd/open-vagrant-registry/internal/db"
)

type VersionTree struct {
	*Version
	Providers []*ProviderTree
}

type ProviderTree struct {
	*Provider
	Architectures []*Architecture
}

// BoxTree loads every version of a box with its providers and architectures
// in three queries. Versions come back newest first.
func (s *Store) BoxTree(ctx context.Context, boxID string) ([]*VersionTree, error) {
	return s.versionTrees(ctx, `v.box_id = ?`, boxID)
}

// VersionTree loads a single version with its providers and architectures.
func (s *Store) VersionTree(ctx context.Context, versionID string) (*VersionTree, error) {
	vs, err := s.versionTrees(ctx, `v.id = ?`, versionID)
	if err != nil {
		return nil, err
	}
	if len(vs) == 0 {
		return nil, ErrNotFound
	}
	return vs[0], nil
}

func (s *Store) versionTrees(ctx context.Context, where string, arg any) ([]*VersionTree, error) {
	rows, err := s.db.Query(ctx, `SELECT v.id, v.box_id, v.name, v.state, v.description, v.released_at, v.created_at, v.updated_at FROM versions v WHERE `+where+` ORDER BY v.created_at DESC, v.name DESC`, arg)
	if err != nil {
		return nil, err
	}
	var out []*VersionTree
	byID := map[string]*VersionTree{}
	for rows.Next() {
		v, err := scanVersion(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		vt := &VersionTree{Version: v}
		out = append(out, vt)
		byID[v.ID] = vt
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(out) == 0 {
		return out, err
	}

	rows, err = s.db.Query(ctx, `SELECT p.id, p.version_id, p.name, p.created_at, p.updated_at FROM providers p JOIN versions v ON v.id = p.version_id WHERE `+where+` ORDER BY p.name`, arg)
	if err != nil {
		return nil, err
	}
	provs := map[string]*ProviderTree{}
	for rows.Next() {
		p, err := scanProvider(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		pt := &ProviderTree{Provider: p}
		provs[p.ID] = pt
		byID[p.VersionID].Providers = append(byID[p.VersionID].Providers, pt)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = s.db.Query(ctx, `SELECT a.id, a.provider_id, a.architecture_type, a.is_default, a.download_url, a.checksum, a.checksum_type, a.size, a.object_key, a.pending_object, a.created_at, a.updated_at
		FROM architectures a JOIN providers p ON p.id = a.provider_id JOIN versions v ON v.id = p.version_id WHERE `+where+` ORDER BY a.architecture_type`, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		a, err := scanArch(rows)
		if err != nil {
			return nil, err
		}
		provs[a.ProviderID].Architectures = append(provs[a.ProviderID].Architectures, a)
	}
	return out, rows.Err()
}

// IndexEntry is one row of the public box search (Discover page).
type IndexEntry struct {
	Box               *Box
	CurrentVersion    string
	VersionUpdatedAt  time.Time
	VersionDesc       string
	ProviderNames     []string
	ArchitectureTypes []string
}

type SearchParams struct {
	Query         string
	Providers     []string
	Architectures []string
	// OrderBy holds HCP-style "field [asc|desc]" entries.
	OrderBy []string
	Page    Page
}

var searchSortable = map[string]string{
	"name":          "b.name",
	"box_name":      "b.name",
	"registry_name": "r.name",
	"downloads":     "b.downloads",
	"created_at":    "b.created_at",
	"updated_at":    "b.updated_at",
}

// Search lists public boxes of activated registries that have at least one
// released version, filtered by text, provider and architecture.
func (s *Store) Search(ctx context.Context, sp SearchParams) ([]*IndexEntry, bool, error) {
	q := `SELECT ` + boxCols + boxFrom + ` WHERE r.activated = ? AND b.is_private = ?
		AND EXISTS (SELECT 1 FROM versions v WHERE v.box_id = b.id AND v.state = ?)`
	args := []any{true, false, VersionActive}

	if t := strings.ToLower(strings.TrimSpace(sp.Query)); t != "" {
		like := "%" + t + "%"
		q += ` AND (LOWER(r.name || '/' || b.name) LIKE ? OR LOWER(b.short_description) LIKE ?)`
		args = append(args, like, like)
	}
	if len(sp.Providers) > 0 || len(sp.Architectures) > 0 {
		sub := `SELECT 1 FROM versions v JOIN providers p ON p.version_id = v.id JOIN architectures a ON a.provider_id = p.id WHERE v.box_id = b.id AND v.state = ?`
		args = append(args, VersionActive)
		if len(sp.Providers) > 0 {
			sub += ` AND p.name IN (` + placeholders(len(sp.Providers)) + `)`
			for _, p := range sp.Providers {
				args = append(args, p)
			}
		}
		if len(sp.Architectures) > 0 {
			sub += ` AND a.architecture_type IN (` + placeholders(len(sp.Architectures)) + `)`
			for _, a := range sp.Architectures {
				args = append(args, a)
			}
		}
		q += ` AND EXISTS (` + sub + `)`
	}

	var order []string
	for _, ob := range sp.OrderBy {
		for _, part := range strings.Split(ob, ",") {
			f := strings.Fields(strings.ToLower(part))
			if len(f) == 0 {
				continue
			}
			col, ok := searchSortable[f[0]]
			if !ok {
				continue
			}
			dir := "ASC"
			if len(f) > 1 && f[1] == "desc" {
				dir = "DESC"
			}
			order = append(order, col+" "+dir)
		}
	}
	if len(order) == 0 {
		order = []string{"b.downloads DESC"}
	}
	order = append(order, "r.name ASC", "b.name ASC")
	lim, largs := sp.Page.sql()
	rows, err := s.db.Query(ctx, q+` ORDER BY `+strings.Join(order, ", ")+lim, append(args, largs...)...)
	if err != nil {
		return nil, false, err
	}
	var boxes []*Box
	for rows.Next() {
		b, err := scanBox(rows)
		if err != nil {
			rows.Close()
			return nil, false, err
		}
		boxes = append(boxes, b)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	boxes, more := trim(boxes, sp.Page)

	out := make([]*IndexEntry, 0, len(boxes))
	for _, b := range boxes {
		e, err := s.indexEntry(ctx, b)
		if err != nil {
			return nil, false, err
		}
		out = append(out, e)
	}
	return out, more, nil
}

// indexEntry fills in the latest released version and the providers and
// architectures available across all released versions.
func (s *Store) indexEntry(ctx context.Context, b *Box) (*IndexEntry, error) {
	e := &IndexEntry{Box: b}
	var released db.Time
	err := s.db.QueryRow(ctx, `SELECT name, description, released_at FROM versions WHERE box_id = ? AND state = ? ORDER BY released_at DESC LIMIT 1`, b.ID, VersionActive).
		Scan(&e.CurrentVersion, &e.VersionDesc, &released)
	if err != nil {
		return nil, mapErr(err)
	}
	e.VersionUpdatedAt = released.Time

	rows, err := s.db.Query(ctx, `SELECT DISTINCT p.name, a.architecture_type FROM versions v JOIN providers p ON p.version_id = v.id JOIN architectures a ON a.provider_id = p.id WHERE v.box_id = ? AND v.state = ?`, b.ID, VersionActive)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	provs, archs := map[string]bool{}, map[string]bool{}
	for rows.Next() {
		var p, a string
		if err := rows.Scan(&p, &a); err != nil {
			return nil, err
		}
		provs[p], archs[a] = true, true
	}
	e.ProviderNames, e.ArchitectureTypes = keys(provs), keys(archs)
	return e, rows.Err()
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
