package hcp

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/darkn3rd/open-vagrant-registry/internal/registry"
	"github.com/darkn3rd/open-vagrant-registry/internal/store"
)

// JSON shapes follow hcp.swagger.json (hashicorp.cloud.vagrant_20220930.*).
// int64/uint64 fields are strings, as protobuf JSON encodes them.

type Location struct {
	OrganizationID string  `json:"organization_id,omitempty"`
	ProjectID      string  `json:"project_id,omitempty"`
	Region         *Region `json:"region,omitempty"`
}

type Region struct {
	Provider string `json:"provider,omitempty"`
	Region   string `json:"region,omitempty"`
}

type Registry struct {
	Name            string    `json:"name"`
	Location        *Location `json:"location,omitempty"`
	Activated       *bool     `json:"activated,omitempty"`
	CreatedAt       string    `json:"created_at,omitempty"`
	UpdatedAt       string    `json:"updated_at,omitempty"`
	Description     *string   `json:"description,omitempty"`
	DescriptionHTML string    `json:"description_html,omitempty"`
	GravatarURL     string    `json:"gravatar_url,omitempty"`
	Boxes           []*Box    `json:"boxes,omitempty"`
}

type Box struct {
	Name             string      `json:"name"`
	Description      *string     `json:"description,omitempty"`
	ShortDescription *string     `json:"short_description,omitempty"`
	IsPrivate        *bool       `json:"is_private,omitempty"`
	CreatedAt        string      `json:"created_at,omitempty"`
	UpdatedAt        string      `json:"updated_at,omitempty"`
	Summary          *BoxSummary `json:"summary,omitempty"`
	Downloads        string      `json:"downloads,omitempty"`
	State            string      `json:"state,omitempty"`
	DescriptionHTML  string      `json:"description_html,omitempty"`
	Versions         []*Version  `json:"versions,omitempty"`
}

type BoxSummary struct {
	VersionsCount    string   `json:"versions_count"`
	ProviderNames    []string `json:"provider_names"`
	LatestReleasedAt string   `json:"latest_released_at,omitempty"`
}

type Version struct {
	Name            string          `json:"name"`
	State           string          `json:"state,omitempty"`
	CreatedAt       string          `json:"created_at,omitempty"`
	UpdatedAt       string          `json:"updated_at,omitempty"`
	Description     *string         `json:"description,omitempty"`
	DescriptionHTML string          `json:"description_html,omitempty"`
	Summary         *VersionSummary `json:"summary,omitempty"`
	Providers       []*Provider     `json:"providers,omitempty"`
}

type VersionSummary struct {
	ProvidersCount string   `json:"providers_count"`
	ProviderNames  []string `json:"provider_names"`
}

type Provider struct {
	Name          string           `json:"name"`
	Architectures []*Architecture  `json:"architectures,omitempty"`
	CreatedAt     string           `json:"created_at,omitempty"`
	UpdatedAt     string           `json:"updated_at,omitempty"`
	Summary       *ProviderSummary `json:"summary,omitempty"`
}

type ProviderSummary struct {
	ArchitecturesCount string   `json:"architectures_count"`
	ArchitectureTypes  []string `json:"architecture_types"`
}

type Architecture struct {
	ArchitectureType string   `json:"architecture_type"`
	Default          *bool    `json:"default,omitempty"`
	BoxData          *BoxData `json:"box_data,omitempty"`
	CreatedAt        string   `json:"created_at,omitempty"`
	UpdatedAt        string   `json:"updated_at,omitempty"`
}

type BoxData struct {
	DownloadURL  *string `json:"download_url,omitempty"`
	Checksum     *string `json:"checksum,omitempty"`
	ChecksumType *string `json:"checksum_type,omitempty"`
	Size         string  `json:"size,omitempty"`
	CreatedAt    string  `json:"created_at,omitempty"`
	UpdatedAt    string  `json:"updated_at,omitempty"`
}

type Index struct {
	BoxName            string   `json:"box_name"`
	RegistryName       string   `json:"registry_name"`
	Description        string   `json:"description,omitempty"`
	ShortDescription   string   `json:"short_description,omitempty"`
	IsPrivate          bool     `json:"is_private"`
	CreatedAt          string   `json:"created_at,omitempty"`
	UpdatedAt          string   `json:"updated_at,omitempty"`
	Downloads          string   `json:"downloads"`
	CurrentVersionName string   `json:"current_version_name,omitempty"`
	VersionUpdatedAt   string   `json:"version_updated_at,omitempty"`
	VersionDescription string   `json:"version_description,omitempty"`
	ProviderNames      []string `json:"provider_names"`
	ArchitectureTypes  []string `json:"architecture_types"`
	Avatar             string   `json:"avatar,omitempty"`
	VCURL              string   `json:"vc_url,omitempty"`
}

type Pagination struct {
	NextPageToken     string `json:"next_page_token,omitempty"`
	PreviousPageToken string `json:"previous_page_token,omitempty"`
}

type Status struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Details []any  `json:"details"`
}

func ts(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func i64(n int64) string { return strconv.FormatInt(n, 10) }

func ptr[T any](v T) *T { return &v }

func toRegistry(r *store.Registry) *Registry {
	out := &Registry{
		Name:            r.Name,
		Location:        &Location{OrganizationID: r.OrganizationID, ProjectID: r.ProjectID},
		Activated:       ptr(r.Activated),
		CreatedAt:       ts(r.CreatedAt),
		UpdatedAt:       ts(r.UpdatedAt),
		Description:     ptr(r.Description),
		DescriptionHTML: registry.RenderMarkdown(r.Description),
	}
	if r.RegionProvider != "" || r.RegionRegion != "" {
		out.Location.Region = &Region{Provider: r.RegionProvider, Region: r.RegionRegion}
	}
	return out
}

// toBox renders a box with its summary and state computed from the version
// tree; versions are included only when expanded.
func toBox(b *store.Box, reg *store.Registry, tree []*store.VersionTree, expanded bool) *Box {
	out := &Box{
		Name:             b.Name,
		Description:      ptr(b.Description),
		ShortDescription: ptr(b.ShortDescription),
		IsPrivate:        ptr(b.IsPrivate),
		CreatedAt:        ts(b.CreatedAt),
		UpdatedAt:        ts(b.UpdatedAt),
		Downloads:        i64(b.Downloads),
		DescriptionHTML:  registry.RenderMarkdown(b.Description),
	}
	provs := map[string]bool{}
	var latest time.Time
	released, releasedWithProviders := 0, 0
	for _, v := range tree {
		for _, p := range v.Providers {
			provs[p.Name] = true
		}
		if v.State == store.VersionActive {
			released++
			if len(v.Providers) > 0 {
				releasedWithProviders++
			}
			if v.ReleasedAt != nil && v.ReleasedAt.After(latest) {
				latest = *v.ReleasedAt
			}
		}
	}
	out.Summary = &BoxSummary{VersionsCount: i64(int64(len(tree))), ProviderNames: sortedKeys(provs), LatestReleasedAt: ts(latest)}
	switch {
	case !reg.Activated:
		out.State = "INACTIVE_OR_UNSPECIFIED"
	case len(tree) == 0:
		out.State = "NO_VERSIONS"
	case released == 0:
		out.State = "NO_RELEASED_VERSIONS"
	case releasedWithProviders == 0:
		out.State = "NO_PROVIDERS"
	default:
		out.State = "AVAILABLE"
	}
	if expanded {
		for _, v := range tree {
			out.Versions = append(out.Versions, toVersion(v, true))
		}
	}
	return out
}

func toVersion(v *store.VersionTree, expanded bool) *Version {
	out := &Version{
		Name:            v.Name,
		State:           v.State,
		CreatedAt:       ts(v.CreatedAt),
		UpdatedAt:       ts(v.UpdatedAt),
		Description:     ptr(v.Description),
		DescriptionHTML: registry.RenderMarkdown(v.Description),
	}
	names := make([]string, 0, len(v.Providers))
	for _, p := range v.Providers {
		names = append(names, p.Name)
		if expanded {
			out.Providers = append(out.Providers, toProvider(p, true))
		}
	}
	out.Summary = &VersionSummary{ProvidersCount: i64(int64(len(v.Providers))), ProviderNames: names}
	return out
}

func toProvider(p *store.ProviderTree, expanded bool) *Provider {
	out := &Provider{Name: p.Name, CreatedAt: ts(p.CreatedAt), UpdatedAt: ts(p.UpdatedAt)}
	types := make([]string, 0, len(p.Architectures))
	for _, a := range p.Architectures {
		types = append(types, a.Type)
		if expanded {
			out.Architectures = append(out.Architectures, toArch(a))
		}
	}
	out.Summary = &ProviderSummary{ArchitecturesCount: i64(int64(len(types))), ArchitectureTypes: types}
	return out
}

// toArch never exposes storage keys; hosted boxes are fetched through the
// download endpoint.
func toArch(a *store.Architecture) *Architecture {
	ct := strings.ToUpper(a.ChecksumType)
	if ct == "" {
		ct = "NONE"
	}
	return &Architecture{
		ArchitectureType: a.Type,
		Default:          ptr(a.Default),
		BoxData: &BoxData{
			DownloadURL:  ptr(a.DownloadURL),
			Checksum:     ptr(a.Checksum),
			ChecksumType: ptr(ct),
			Size:         i64(a.Size),
			CreatedAt:    ts(a.CreatedAt),
			UpdatedAt:    ts(a.UpdatedAt),
		},
		CreatedAt: ts(a.CreatedAt),
		UpdatedAt: ts(a.UpdatedAt),
	}
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
