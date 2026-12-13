// Package vagrantcloud serves the legacy Vagrant Cloud API (v1 and v2) and
// box metadata, which is what the stock vagrant CLI (vagrant_cloud gem 3.x)
// and Packer speak. "username" in these APIs is the registry name.
package vagrantcloud

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/darkn3rd/open-vagrant-registry/internal/api/apiutil"
	"github.com/darkn3rd/open-vagrant-registry/internal/auth"
	"github.com/darkn3rd/open-vagrant-registry/internal/registry"
	"github.com/darkn3rd/open-vagrant-registry/internal/store"
)

// DefaultArch is the architecture given to providers created without one
// (v1 API), matching how HCP labels legacy boxes.
const DefaultArch = "unknown"

type API struct {
	svc *registry.Service
}

func New(svc *registry.Service) *API { return &API{svc: svc} }

// Routes serves /api/v1 or /api/v2. In v1 a provider has no architecture
// segment and maps to its default architecture.
func (a *API) Routes(apiVersion int) chi.Router {
	r := chi.NewRouter()
	r.Get("/authenticate", a.authenticate)
	r.Delete("/authenticate", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	r.Get("/user/{registry}", a.organization)
	r.Get("/search", a.search)
	r.Get("/vagrant/{registry}/{box}", a.metadata)
	r.Post("/boxes", a.createBox)
	r.Route("/box/{registry}/{box}", func(r chi.Router) {
		r.Get("/", a.getBox)
		r.Put("/", a.updateBox)
		r.Delete("/", a.deleteBox)
		r.Post("/versions", a.createVersion)
		r.Route("/version/{version}", func(r chi.Router) {
			r.Get("/", a.getVersion)
			r.Put("/", a.updateVersion)
			r.Delete("/", a.deleteVersion)
			r.Put("/release", a.release)
			r.Put("/revoke", a.revoke)
			r.Post("/providers", a.createProvider)
			p := "/provider/{provider}"
			if apiVersion >= 2 {
				p += "/{arch}"
			}
			r.Route(p, func(r chi.Router) {
				r.Get("/", a.getProvider)
				r.Put("/", a.updateProvider)
				r.Delete("/", a.deleteProvider)
				r.Get("/upload", a.upload)
				r.Get("/upload/direct", a.directUpload)
				r.Put("/upload/direct/complete/{object}", a.completeDirect)
			})
		})
	})
	return r
}

// DownloadRoutes serves the .box URLs that metadata points at. They resolve
// to a fresh storage URL (or the external URL) and count the download.
func (a *API) DownloadRoutes(r chi.Router) {
	r.Get("/{registry}/boxes/{box}/versions/{version}/providers/{provider}/{arch}/vagrant.box", a.downloadBox)
	r.Get("/{registry}/boxes/{box}/versions/{version}/providers/{providerFile}", a.downloadBox)
}

// MetadataOrUI answers GET /{registry}/{box}: Vagrant asks for JSON
// metadata there; browsers get the UI.
func (a *API) MetadataOrUI(ui http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.Header.Get("Accept"), "application/json") {
			a.metadata(w, r)
			return
		}
		ui.ServeHTTP(w, r)
	}
}

func writeErr(w http.ResponseWriter, r *http.Request, err error) {
	status, msg := apiutil.HTTPStatus(r, err)
	apiutil.WriteJSON(w, status, map[string]any{"errors": []string{msg}, "success": false})
}

func ok(w http.ResponseWriter, v any) { apiutil.WriteJSON(w, http.StatusOK, v) }

func param(r *http.Request, name string) string {
	v := chi.URLParam(r, name)
	if u, err := url.PathUnescape(v); err == nil {
		return u
	}
	return v
}

func ts(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// ---- JSON views ----

func (a *API) boxURLBase(reg, box string) string {
	return a.svc.PublicURL + "/" + url.PathEscape(reg) + "/boxes/" + url.PathEscape(box)
}

func (a *API) providerJSON(reg, box, version string, p *store.ProviderTree, arch *store.Architecture) map[string]any {
	download := a.boxURLBase(reg, box) + "/versions/" + url.PathEscape(version) + "/providers/" +
		url.PathEscape(p.Name) + "/" + url.PathEscape(arch.Type) + "/vagrant.box"
	var original any
	if arch.DownloadURL != "" {
		original = arch.DownloadURL
	}
	var checksum, ctype any
	if arch.Checksum != "" {
		checksum, ctype = arch.Checksum, arch.ChecksumType
	}
	return map[string]any{
		"name":                 p.Name,
		"hosted":               arch.Hosted(),
		"hosted_token":         nil,
		"original_url":         original,
		"download_url":         download,
		"url":                  download,
		"checksum":             checksum,
		"checksum_type":        ctype,
		"architecture":         arch.Type,
		"default_architecture": arch.Default,
		"created_at":           ts(arch.CreatedAt),
		"updated_at":           ts(arch.UpdatedAt),
	}
}

func status(state string) string { return strings.ToLower(state) }

func (a *API) versionJSON(reg, box string, v *store.VersionTree) map[string]any {
	providers := []any{}
	for _, p := range v.Providers {
		for _, arch := range p.Architectures {
			providers = append(providers, a.providerJSON(reg, box, v.Name, p, arch))
		}
	}
	base := a.svc.PublicURL + "/api/v2/box/" + url.PathEscape(reg) + "/" + url.PathEscape(box) + "/version/" + url.PathEscape(v.Name)
	return map[string]any{
		"version":              v.Name,
		"number":               v.Name,
		"status":               status(v.State),
		"description_markdown": v.Description,
		"description":          v.Description,
		"description_html":     registry.RenderMarkdown(v.Description),
		"created_at":           ts(v.CreatedAt),
		"updated_at":           ts(v.UpdatedAt),
		"release_url":          base + "/release",
		"revoke_url":           base + "/revoke",
		"providers":            providers,
	}
}

// boxSummaryJSON is a box as listed by /user/{name} and /search: without
// "versions". The vagrant_cloud gem loads versions on demand and appends
// them to any it already has, so listing them here would show each twice.
func (a *API) boxSummaryJSON(ref *registry.Ref, tree []*store.VersionTree) map[string]any {
	b := a.boxJSON(ref, tree)
	delete(b, "versions")
	return b
}

func (a *API) boxJSON(ref *registry.Ref, tree []*store.VersionTree) map[string]any {
	b := ref.Box
	versions := []any{}
	var current any
	for _, v := range tree {
		vj := a.versionJSON(b.RegistryName, b.Name, v)
		versions = append(versions, vj)
		if current == nil && v.State == store.VersionActive {
			current = vj
		}
	}
	return map[string]any{
		"tag":                  b.RegistryName + "/" + b.Name,
		"username":             b.RegistryName,
		"name":                 b.Name,
		"short_description":    b.ShortDescription,
		"description_markdown": b.Description,
		"description":          b.Description,
		"description_html":     registry.RenderMarkdown(b.Description),
		"private":              b.IsPrivate,
		"downloads":            b.Downloads,
		"created_at":           ts(b.CreatedAt),
		"updated_at":           ts(b.UpdatedAt),
		"current_version":      current,
		"versions":             versions,
	}
}

// ---- auth / org / search ----

func (a *API) authenticate(w http.ResponseWriter, r *http.Request) {
	p := auth.FromContext(r.Context())
	if p == nil {
		writeErr(w, r, &registry.Error{Code: registry.CodeUnauthenticated, Msg: "authentication required"})
		return
	}
	ok(w, map[string]any{"token": nil, "user": map[string]any{"username": p.DisplayName()}})
}

func (a *API) organization(w http.ResponseWriter, r *http.Request) {
	ref, err := a.svc.Registry(r.Context(), param(r, "registry"), registry.Read)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	list, _, err := a.svc.Store.ListBoxes(r.Context(), ref.Registry.ID, store.Page{Limit: 1000})
	if err != nil {
		writeErr(w, r, err)
		return
	}
	boxes := []any{}
	for _, b := range list {
		if b.IsPrivate && !ref.Member() {
			continue
		}
		bref := *ref
		bref.Box = b
		tree, err := a.svc.VisibleTree(r.Context(), &bref)
		if err != nil {
			writeErr(w, r, err)
			return
		}
		boxes = append(boxes, a.boxSummaryJSON(&bref, tree))
	}
	ok(w, map[string]any{
		"username":         ref.Registry.Name,
		"avatar_url":       "",
		"profile_html":     registry.RenderMarkdown(ref.Registry.Description),
		"profile_markdown": ref.Registry.Description,
		"boxes":            boxes,
	})
}

func (a *API) search(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 100 {
		limit = 10
	}
	pg, _ := strconv.Atoi(q.Get("page"))
	if pg < 1 {
		pg = 1
	}
	sort := map[string]string{"downloads": "downloads", "created": "created_at", "updated": "updated_at"}[q.Get("sort")]
	if sort == "" {
		sort = "downloads"
	}
	order := "desc"
	if q.Get("order") == "asc" {
		order = "asc"
	}
	sp := store.SearchParams{
		Query:         q.Get("q"),
		Providers:     apiutil.QueryList(r, "provider"),
		Architectures: apiutil.QueryList(r, "architecture"),
		OrderBy:       []string{sort + " " + order},
		Page:          store.Page{Offset: (pg - 1) * limit, Limit: limit},
	}
	entries, _, err := a.svc.Store.Search(r.Context(), sp)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	boxes := []any{}
	for _, e := range entries {
		ref, err := a.svc.Box(r.Context(), e.Box.RegistryName, e.Box.Name, registry.Read)
		if err != nil {
			continue
		}
		tree, err := a.svc.VisibleTree(r.Context(), ref)
		if err != nil {
			writeErr(w, r, err)
			return
		}
		boxes = append(boxes, a.boxSummaryJSON(ref, tree))
	}
	ok(w, map[string]any{"boxes": boxes})
}

// ---- metadata ----

// metadata is the document `vagrant box add` and `vagrant up` read. Only
// released versions are listed.
func (a *API) metadata(w http.ResponseWriter, r *http.Request) {
	ref, err := a.svc.Box(r.Context(), param(r, "registry"), param(r, "box"), registry.Read)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	tree, err := a.svc.Store.BoxTree(r.Context(), ref.Box.ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	versions := []any{}
	for _, v := range tree {
		if v.State != store.VersionActive {
			continue
		}
		vj := a.versionJSON(ref.Box.RegistryName, ref.Box.Name, v)
		versions = append(versions, map[string]any{
			"version":          v.Name,
			"status":           "active",
			"description_html": vj["description_html"],
			"providers":        vj["providers"],
		})
	}
	ok(w, map[string]any{
		"name":              ref.Box.RegistryName + "/" + ref.Box.Name,
		"description":       ref.Box.ShortDescription,
		"short_description": ref.Box.ShortDescription,
		"versions":          versions,
	})
}

// ---- boxes ----

type boxBody struct {
	Box struct {
		Username         string  `json:"username"`
		Name             string  `json:"name"`
		ShortDescription *string `json:"short_description"`
		Description      *string `json:"description"`
		IsPrivate        *bool   `json:"is_private"`
	} `json:"box"`
}

func (b *boxBody) input() registry.BoxInput {
	return registry.BoxInput{Name: b.Box.Name, ShortDescription: b.Box.ShortDescription, Description: b.Box.Description, IsPrivate: b.Box.IsPrivate}
}

func (a *API) createBox(w http.ResponseWriter, r *http.Request) {
	var in boxBody
	if err := apiutil.DecodeJSON(r, &in); err != nil {
		writeErr(w, r, err)
		return
	}
	ref, err := a.svc.Registry(r.Context(), in.Box.Username, registry.Write)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	b, err := a.svc.CreateBox(r.Context(), ref, in.input())
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ref.Box = b
	ok(w, a.boxJSON(ref, nil))
}

func (a *API) boxRef(r *http.Request, need registry.Access) (*registry.Ref, error) {
	return a.svc.Box(r.Context(), param(r, "registry"), param(r, "box"), need)
}

func (a *API) writeBox(w http.ResponseWriter, r *http.Request, ref *registry.Ref) {
	tree, err := a.svc.VisibleTree(r.Context(), ref)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ok(w, a.boxJSON(ref, tree))
}

func (a *API) getBox(w http.ResponseWriter, r *http.Request) {
	ref, err := a.boxRef(r, registry.Read)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	a.writeBox(w, r, ref)
}

func (a *API) updateBox(w http.ResponseWriter, r *http.Request) {
	ref, err := a.boxRef(r, registry.Write)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	var in boxBody
	if err := apiutil.DecodeJSON(r, &in); err != nil {
		writeErr(w, r, err)
		return
	}
	if err := a.svc.UpdateBox(r.Context(), ref, in.input()); err != nil {
		writeErr(w, r, err)
		return
	}
	a.writeBox(w, r, ref)
}

func (a *API) deleteBox(w http.ResponseWriter, r *http.Request) {
	ref, err := a.boxRef(r, registry.Write)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	tree, _ := a.svc.VisibleTree(r.Context(), ref)
	body := a.boxJSON(ref, tree)
	if err := a.svc.DeleteBox(r.Context(), ref); err != nil {
		writeErr(w, r, err)
		return
	}
	ok(w, body)
}

// ---- versions ----

type versionBody struct {
	Version struct {
		Version     *string `json:"version"`
		Description *string `json:"description"`
	} `json:"version"`
}

func (a *API) versionRef(r *http.Request, need registry.Access) (*registry.Ref, error) {
	return a.svc.Version(r.Context(), param(r, "registry"), param(r, "box"), param(r, "version"), need)
}

func (a *API) writeVersion(w http.ResponseWriter, r *http.Request, ref *registry.Ref) {
	vt, err := a.svc.Store.VersionTree(r.Context(), ref.Version.ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ok(w, a.versionJSON(ref.Box.RegistryName, ref.Box.Name, vt))
}

func (a *API) createVersion(w http.ResponseWriter, r *http.Request) {
	ref, err := a.boxRef(r, registry.Write)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	var in versionBody
	if err := apiutil.DecodeJSON(r, &in); err != nil {
		writeErr(w, r, err)
		return
	}
	var name, desc string
	if in.Version.Version != nil {
		name = *in.Version.Version
	}
	if in.Version.Description != nil {
		desc = *in.Version.Description
	}
	if ref.Version, err = a.svc.CreateVersion(r.Context(), ref, name, desc); err != nil {
		writeErr(w, r, err)
		return
	}
	a.writeVersion(w, r, ref)
}

func (a *API) getVersion(w http.ResponseWriter, r *http.Request) {
	ref, err := a.versionRef(r, registry.Read)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	a.writeVersion(w, r, ref)
}

func (a *API) updateVersion(w http.ResponseWriter, r *http.Request) {
	ref, err := a.versionRef(r, registry.Write)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	var in versionBody
	if err := apiutil.DecodeJSON(r, &in); err != nil {
		writeErr(w, r, err)
		return
	}
	if err := a.svc.UpdateVersion(r.Context(), ref, in.Version.Version, in.Version.Description); err != nil {
		writeErr(w, r, err)
		return
	}
	a.writeVersion(w, r, ref)
}

func (a *API) deleteVersion(w http.ResponseWriter, r *http.Request) {
	ref, err := a.versionRef(r, registry.Write)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	vt, err := a.svc.Store.VersionTree(r.Context(), ref.Version.ID)
	if err == nil {
		err = a.svc.DeleteVersion(r.Context(), ref)
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ok(w, a.versionJSON(ref.Box.RegistryName, ref.Box.Name, vt))
}

func (a *API) release(w http.ResponseWriter, r *http.Request) {
	ref, err := a.versionRef(r, registry.Write)
	if err == nil {
		err = a.svc.ReleaseVersion(r.Context(), ref)
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	a.writeVersion(w, r, ref)
}

func (a *API) revoke(w http.ResponseWriter, r *http.Request) {
	ref, err := a.versionRef(r, registry.Write)
	if err == nil {
		err = a.svc.RevokeVersion(r.Context(), ref)
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	a.writeVersion(w, r, ref)
}

// ---- providers (provider + architecture pairs) ----

type providerBody struct {
	Provider struct {
		Name                *string `json:"name"`
		URL                 *string `json:"url"`
		Checksum            *string `json:"checksum"`
		ChecksumType        *string `json:"checksum_type"`
		Architecture        *string `json:"architecture"`
		DefaultArchitecture *bool   `json:"default_architecture"`
	} `json:"provider"`
}

func (p *providerBody) archInput() registry.ArchInput {
	return registry.ArchInput{
		Type:         p.Provider.Architecture,
		Default:      p.Provider.DefaultArchitecture,
		DownloadURL:  p.Provider.URL,
		Checksum:     p.Provider.Checksum,
		ChecksumType: p.Provider.ChecksumType,
	}
}

// providerRef resolves a provider and its architecture: the {arch} path
// segment in v2, the default architecture in v1.
func (a *API) providerRef(r *http.Request, need registry.Access) (*registry.Ref, error) {
	ref, err := a.svc.Provider(r.Context(), param(r, "registry"), param(r, "box"), param(r, "version"), param(r, "provider"), need)
	if err != nil {
		return nil, err
	}
	if arch := param(r, "arch"); arch != "" {
		ref.Arch, err = a.svc.Store.GetArchitecture(r.Context(), ref.Provider.ID, arch)
		if err != nil {
			return nil, &registry.Error{Code: registry.CodeNotFound, Msg: "provider " + ref.Provider.Name + " has no architecture " + arch}
		}
		return ref, nil
	}
	archs, _, err := a.svc.Store.ListArchitectures(r.Context(), ref.Provider.ID, store.Page{Limit: 1000})
	if err != nil {
		return nil, err
	}
	for _, x := range archs {
		if x.Default || ref.Arch == nil {
			ref.Arch = x
		}
	}
	if ref.Arch == nil {
		return nil, &registry.Error{Code: registry.CodeNotFound, Msg: "provider " + ref.Provider.Name + " has no architectures"}
	}
	return ref, nil
}

func (a *API) writeProvider(w http.ResponseWriter, ref *registry.Ref) {
	pt := &store.ProviderTree{Provider: ref.Provider, Architectures: []*store.Architecture{ref.Arch}}
	ok(w, a.providerJSON(ref.Box.RegistryName, ref.Box.Name, ref.Version.Name, pt, ref.Arch))
}

// createProvider adds an architecture, creating the provider if needed.
func (a *API) createProvider(w http.ResponseWriter, r *http.Request) {
	ref, err := a.versionRef(r, registry.Write)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	var in providerBody
	if err := apiutil.DecodeJSON(r, &in); err != nil {
		writeErr(w, r, err)
		return
	}
	if in.Provider.Name == nil || *in.Provider.Name == "" {
		writeErr(w, r, &registry.Error{Code: registry.CodeInvalid, Msg: "provider name is required"})
		return
	}
	if in.Provider.Architecture == nil || *in.Provider.Architecture == "" {
		def := DefaultArch
		in.Provider.Architecture = &def
	}
	ref.Provider, err = a.svc.Store.GetProvider(r.Context(), ref.Version.ID, *in.Provider.Name)
	if err == store.ErrNotFound {
		ref.Provider, err = a.svc.CreateProvider(r.Context(), ref, *in.Provider.Name)
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	if ref.Arch, err = a.svc.CreateArch(r.Context(), ref, in.archInput()); err != nil {
		writeErr(w, r, err)
		return
	}
	a.writeProvider(w, ref)
}

func (a *API) getProvider(w http.ResponseWriter, r *http.Request) {
	ref, err := a.providerRef(r, registry.Read)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	a.writeProvider(w, ref)
}

// updateProvider can rename the provider and change the architecture.
func (a *API) updateProvider(w http.ResponseWriter, r *http.Request) {
	ref, err := a.providerRef(r, registry.Write)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	var in providerBody
	if err := apiutil.DecodeJSON(r, &in); err != nil {
		writeErr(w, r, err)
		return
	}
	if in.Provider.Name != nil && *in.Provider.Name != ref.Provider.Name {
		if err := a.svc.UpdateProvider(r.Context(), ref, *in.Provider.Name); err != nil {
			writeErr(w, r, err)
			return
		}
	}
	if err := a.svc.UpdateArch(r.Context(), ref, in.archInput()); err != nil {
		writeErr(w, r, err)
		return
	}
	a.writeProvider(w, ref)
}

// deleteProvider removes the architecture, and the provider with its last
// architecture.
func (a *API) deleteProvider(w http.ResponseWriter, r *http.Request) {
	ref, err := a.providerRef(r, registry.Write)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	pt := &store.ProviderTree{Provider: ref.Provider, Architectures: []*store.Architecture{ref.Arch}}
	body := a.providerJSON(ref.Box.RegistryName, ref.Box.Name, ref.Version.Name, pt, ref.Arch)
	if err := a.svc.DeleteArch(r.Context(), ref); err != nil {
		writeErr(w, r, err)
		return
	}
	rest, _, err := a.svc.Store.ListArchitectures(r.Context(), ref.Provider.ID, store.Page{Limit: 1})
	if err == nil && len(rest) == 0 {
		ref.Arch = nil
		err = a.svc.DeleteProvider(r.Context(), ref)
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ok(w, body)
}

// ---- uploads and downloads ----

func (a *API) upload(w http.ResponseWriter, r *http.Request) {
	ref, err := a.providerRef(r, registry.Write)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ok(w, map[string]any{"upload_path": a.svc.UploadURL(ref), "token": nil})
}

func (a *API) directUpload(w http.ResponseWriter, r *http.Request) {
	ref, err := a.providerRef(r, registry.Write)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	base := a.svc.PublicURL + "/api/v2/box/" + url.PathEscape(ref.Box.RegistryName) + "/" + url.PathEscape(ref.Box.Name) +
		"/version/" + url.PathEscape(ref.Version.Name) + "/provider/" + url.PathEscape(ref.Provider.Name) + "/" +
		url.PathEscape(ref.Arch.Type) + "/upload/direct/complete/"
	du, err := a.svc.StartDirectUpload(r.Context(), ref, func(obj string) string { return base + url.PathEscape(obj) })
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ok(w, map[string]any{"upload_path": du.URL, "callback": du.Callback})
}

func (a *API) completeDirect(w http.ResponseWriter, r *http.Request) {
	ref, err := a.providerRef(r, registry.Write)
	if err == nil {
		err = a.svc.CompleteDirectUpload(r.Context(), ref, param(r, "object"))
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	a.writeProvider(w, ref)
}

func (a *API) downloadBox(w http.ResponseWriter, r *http.Request) {
	provider, arch := param(r, "provider"), param(r, "arch")
	if f := param(r, "providerFile"); f != "" {
		// v1 form: providers/{provider}.box
		provider = strings.TrimSuffix(f, ".box")
	}
	ref, err := a.svc.Provider(r.Context(), param(r, "registry"), param(r, "box"), param(r, "version"), provider, registry.Read)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	if arch == "" {
		archs, _, err := a.svc.Store.ListArchitectures(r.Context(), ref.Provider.ID, store.Page{Limit: 1000})
		if err != nil {
			writeErr(w, r, err)
			return
		}
		for _, x := range archs {
			if x.Default || ref.Arch == nil {
				ref.Arch = x
			}
		}
	} else {
		ref.Arch, err = a.svc.Store.GetArchitecture(r.Context(), ref.Provider.ID, arch)
	}
	if err != nil || ref.Arch == nil {
		writeErr(w, r, &registry.Error{Code: registry.CodeNotFound, Msg: "architecture not found"})
		return
	}
	u, err := a.svc.DownloadURL(r.Context(), ref)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	http.Redirect(w, r, u, http.StatusFound)
}
