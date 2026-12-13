// Package hcp serves the HCP Vagrant Box Registry API, version 2022-09-30,
// as described by hcp.swagger.json.
package hcp

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/darkn3rd/open-vagrant-registry/internal/api/apiutil"
	"github.com/darkn3rd/open-vagrant-registry/internal/registry"
	"github.com/darkn3rd/open-vagrant-registry/internal/store"
)

const Prefix = "/vagrant/2022-09-30"

type API struct {
	svc *registry.Service
}

func New(svc *registry.Service) *API { return &API{svc: svc} }

func (a *API) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/registries", a.listRegistries)
	r.Post("/registries", a.createRegistry)
	r.Get("/search", a.search)

	r.Route("/registry/{registry}", func(r chi.Router) {
		r.Get("/", a.readRegistry)
		r.Put("/", a.updateRegistry)
		r.Delete("/", a.deleteRegistry)
		r.Put("/activate", a.setActivated(true))
		r.Put("/deactivate", a.setActivated(false))
		r.Get("/boxes", a.listBoxes)
		r.Post("/boxes", a.createBox)

		r.Route("/box/{box}", func(r chi.Router) {
			r.Get("/", a.readBox)
			r.Put("/", a.updateBox)
			r.Delete("/", a.deleteBox)
			r.Get("/versions", a.listVersions)
			r.Post("/versions", a.createVersion)

			r.Route("/version/{version}", func(r chi.Router) {
				r.Get("/", a.readVersion)
				r.Put("/", a.updateVersion)
				r.Delete("/", a.deleteVersion)
				r.Put("/release", a.releaseVersion)
				r.Put("/revoke", a.revokeVersion)
				r.Get("/providers", a.listProviders)
				r.Post("/providers", a.createProvider)

				r.Route("/provider/{provider}", func(r chi.Router) {
					r.Get("/", a.readProvider)
					r.Put("/", a.updateProvider)
					r.Delete("/", a.deleteProvider)
					r.Get("/architectures", a.listArchitectures)
					r.Post("/architectures", a.createArchitecture)

					r.Route("/architecture/{architecture}", func(r chi.Router) {
						r.Get("/", a.readArchitecture)
						r.Put("/", a.updateArchitecture)
						r.Delete("/", a.deleteArchitecture)
						r.Get("/upload", a.upload)
						r.Get("/direct/upload", a.directUpload)
						r.Put("/direct/complete/{object}", a.completeDirectUpload)
						r.Get("/download", a.download)
					})
				})
			})
		})
	})
	return r
}

// grpcCode maps registry error classes onto google.rpc.Code values.
var grpcCode = map[int]int{
	http.StatusBadRequest:          3,  // INVALID_ARGUMENT
	http.StatusNotFound:            5,  // NOT_FOUND
	http.StatusConflict:            6,  // ALREADY_EXISTS
	http.StatusForbidden:           7,  // PERMISSION_DENIED
	http.StatusPreconditionFailed:  9,  // FAILED_PRECONDITION
	http.StatusInternalServerError: 13, // INTERNAL
	http.StatusUnauthorized:        16, // UNAUTHENTICATED
}

func writeErr(w http.ResponseWriter, r *http.Request, err error) {
	status, msg := apiutil.HTTPStatus(r, err)
	if status == http.StatusPreconditionFailed {
		// gRPC-gateway reports FAILED_PRECONDITION as 400.
		apiutil.WriteJSON(w, http.StatusBadRequest, Status{Code: 9, Message: msg, Details: []any{}})
		return
	}
	apiutil.WriteJSON(w, status, Status{Code: grpcCode[status], Message: msg, Details: []any{}})
}

func ok(w http.ResponseWriter, v any) { apiutil.WriteJSON(w, http.StatusOK, v) }

func empty(w http.ResponseWriter) { ok(w, struct{}{}) }

func param(r *http.Request, name string) string {
	v := chi.URLParam(r, name)
	if u, err := url.PathUnescape(v); err == nil {
		return u
	}
	return v
}

func expanded(r *http.Request) bool {
	b, _ := strconv.ParseBool(r.URL.Query().Get("expanded"))
	return b
}

func page(r *http.Request) store.Page {
	off, lim := apiutil.PageFromQuery(r, "pagination.", 100)
	return store.Page{Offset: off, Limit: lim}
}

func pagination(p store.Page, n int, more bool) *Pagination {
	out := &Pagination{}
	if more {
		out.NextPageToken = apiutil.PageToken(p.Offset + n)
	}
	if p.Offset > 0 {
		prev := p.Offset - p.Limit
		if prev < 0 {
			prev = 0
		}
		out.PreviousPageToken = apiutil.PageToken(prev)
	}
	return out
}

// ---- registries ----

func (a *API) listRegistries(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p := page(r)
	regs, more, err := a.svc.ListRegistries(r.Context(), q.Get("location.organization_id"), q.Get("location.project_id"), p)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	out := make([]*Registry, 0, len(regs))
	for _, reg := range regs {
		out = append(out, toRegistry(reg))
	}
	ok(w, map[string]any{"registries": out, "pagination": pagination(p, len(regs), more)})
}

func (a *API) createRegistry(w http.ResponseWriter, r *http.Request) {
	var in Registry
	if err := apiutil.DecodeJSON(r, &in); err != nil {
		writeErr(w, r, err)
		return
	}
	var loc Location
	if in.Location != nil {
		loc = *in.Location
	}
	// grpc-gateway clients may also send the location as query parameters.
	q := r.URL.Query()
	if loc.OrganizationID == "" {
		loc.OrganizationID = q.Get("location.organization_id")
	}
	if loc.ProjectID == "" {
		loc.ProjectID = q.Get("location.project_id")
	}
	desc := ""
	if in.Description != nil {
		desc = *in.Description
	}
	reg, err := a.svc.CreateRegistry(r.Context(), loc.OrganizationID, loc.ProjectID, in.Name, desc)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ok(w, map[string]any{"registry": toRegistry(reg)})
}

func (a *API) readRegistry(w http.ResponseWriter, r *http.Request) {
	ref, err := a.svc.Registry(r.Context(), param(r, "registry"), registry.Read)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	out := toRegistry(ref.Registry)
	if expanded(r) {
		boxes, err := a.boxes(r, ref, store.Page{Limit: 1000})
		if err != nil {
			writeErr(w, r, err)
			return
		}
		out.Boxes = boxes
	}
	ok(w, map[string]any{"registry": out})
}

func (a *API) updateRegistry(w http.ResponseWriter, r *http.Request) {
	ref, err := a.svc.Registry(r.Context(), param(r, "registry"), registry.Admin)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	var in Registry
	if err := apiutil.DecodeJSON(r, &in); err != nil {
		writeErr(w, r, err)
		return
	}
	if err := a.svc.UpdateRegistry(r.Context(), ref, in.Description); err != nil {
		writeErr(w, r, err)
		return
	}
	ok(w, map[string]any{"registry": toRegistry(ref.Registry)})
}

func (a *API) deleteRegistry(w http.ResponseWriter, r *http.Request) {
	ref, err := a.svc.Registry(r.Context(), param(r, "registry"), registry.Admin)
	if err == nil {
		err = a.svc.DeleteRegistry(r.Context(), ref)
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	empty(w)
}

func (a *API) setActivated(on bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ref, err := a.svc.Registry(r.Context(), param(r, "registry"), registry.Admin)
		if err == nil {
			err = a.svc.SetRegistryActivated(r.Context(), ref, on)
		}
		if err != nil {
			writeErr(w, r, err)
			return
		}
		empty(w)
	}
}

// ---- boxes ----

// boxes lists the boxes of a registry that the caller may see.
func (a *API) boxes(r *http.Request, ref *registry.Ref, p store.Page) ([]*Box, error) {
	out, _, err := a.boxesPage(r, ref, p)
	return out, err
}

func (a *API) boxesPage(r *http.Request, ref *registry.Ref, p store.Page) ([]*Box, bool, error) {
	list, more, err := a.svc.Store.ListBoxes(r.Context(), ref.Registry.ID, p)
	if err != nil {
		return nil, false, err
	}
	out := make([]*Box, 0, len(list))
	for _, b := range list {
		if b.IsPrivate && !ref.Member() {
			continue
		}
		bref := *ref
		bref.Box = b
		tree, err := a.svc.VisibleTree(r.Context(), &bref)
		if err != nil {
			return nil, false, err
		}
		out = append(out, toBox(b, ref.Registry, tree, expanded(r)))
	}
	return out, more, nil
}

func (a *API) listBoxes(w http.ResponseWriter, r *http.Request) {
	ref, err := a.svc.Registry(r.Context(), param(r, "registry"), registry.Read)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	p := page(r)
	boxes, more, err := a.boxesPage(r, ref, p)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ok(w, map[string]any{"boxes": boxes, "pagination": pagination(p, len(boxes), more)})
}

func boxInput(in *Box) registry.BoxInput {
	return registry.BoxInput{Name: in.Name, ShortDescription: in.ShortDescription, Description: in.Description, IsPrivate: in.IsPrivate}
}

func (a *API) createBox(w http.ResponseWriter, r *http.Request) {
	ref, err := a.svc.Registry(r.Context(), param(r, "registry"), registry.Write)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	var in Box
	if err := apiutil.DecodeJSON(r, &in); err != nil {
		writeErr(w, r, err)
		return
	}
	b, err := a.svc.CreateBox(r.Context(), ref, boxInput(&in))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ok(w, map[string]any{"box": toBox(b, ref.Registry, nil, false)})
}

func (a *API) boxRef(r *http.Request, need registry.Access) (*registry.Ref, error) {
	return a.svc.Box(r.Context(), param(r, "registry"), param(r, "box"), need)
}

func (a *API) writeBox(w http.ResponseWriter, r *http.Request, ref *registry.Ref, exp bool) {
	tree, err := a.svc.VisibleTree(r.Context(), ref)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ok(w, map[string]any{"box": toBox(ref.Box, ref.Registry, tree, exp)})
}

func (a *API) readBox(w http.ResponseWriter, r *http.Request) {
	ref, err := a.boxRef(r, registry.Read)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	a.writeBox(w, r, ref, expanded(r))
}

func (a *API) updateBox(w http.ResponseWriter, r *http.Request) {
	ref, err := a.boxRef(r, registry.Write)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	var in Box
	if err := apiutil.DecodeJSON(r, &in); err != nil {
		writeErr(w, r, err)
		return
	}
	if err := a.svc.UpdateBox(r.Context(), ref, boxInput(&in)); err != nil {
		writeErr(w, r, err)
		return
	}
	a.writeBox(w, r, ref, false)
}

func (a *API) deleteBox(w http.ResponseWriter, r *http.Request) {
	ref, err := a.boxRef(r, registry.Write)
	if err == nil {
		err = a.svc.DeleteBox(r.Context(), ref)
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	empty(w)
}

// ---- versions ----

func (a *API) versionRef(r *http.Request, need registry.Access) (*registry.Ref, error) {
	return a.svc.Version(r.Context(), param(r, "registry"), param(r, "box"), param(r, "version"), need)
}

func (a *API) listVersions(w http.ResponseWriter, r *http.Request) {
	ref, err := a.boxRef(r, registry.Read)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	tree, err := a.svc.VisibleTree(r.Context(), ref)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	p := page(r)
	start := min(p.Offset, len(tree))
	end := min(start+p.Limit, len(tree))
	out := make([]*Version, 0, end-start)
	for _, v := range tree[start:end] {
		out = append(out, toVersion(v, expanded(r)))
	}
	ok(w, map[string]any{"versions": out, "pagination": pagination(p, len(out), end < len(tree))})
}

func (a *API) createVersion(w http.ResponseWriter, r *http.Request) {
	ref, err := a.boxRef(r, registry.Write)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	var in Version
	if err := apiutil.DecodeJSON(r, &in); err != nil {
		writeErr(w, r, err)
		return
	}
	desc := ""
	if in.Description != nil {
		desc = *in.Description
	}
	v, err := a.svc.CreateVersion(r.Context(), ref, in.Name, desc)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ok(w, map[string]any{"version": toVersion(&store.VersionTree{Version: v}, false)})
}

func (a *API) writeVersion(w http.ResponseWriter, r *http.Request, ref *registry.Ref, exp bool) {
	vt, err := a.svc.Store.VersionTree(r.Context(), ref.Version.ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ok(w, map[string]any{"version": toVersion(vt, exp)})
}

func (a *API) readVersion(w http.ResponseWriter, r *http.Request) {
	ref, err := a.versionRef(r, registry.Read)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	a.writeVersion(w, r, ref, expanded(r))
}

func (a *API) updateVersion(w http.ResponseWriter, r *http.Request) {
	ref, err := a.versionRef(r, registry.Write)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	var in Version
	if err := apiutil.DecodeJSON(r, &in); err != nil {
		writeErr(w, r, err)
		return
	}
	if err := a.svc.UpdateVersion(r.Context(), ref, &in.Name, in.Description); err != nil {
		writeErr(w, r, err)
		return
	}
	a.writeVersion(w, r, ref, false)
}

func (a *API) deleteVersion(w http.ResponseWriter, r *http.Request) {
	ref, err := a.versionRef(r, registry.Write)
	if err == nil {
		err = a.svc.DeleteVersion(r.Context(), ref)
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	empty(w)
}

func (a *API) releaseVersion(w http.ResponseWriter, r *http.Request) {
	ref, err := a.versionRef(r, registry.Write)
	if err == nil {
		err = a.svc.ReleaseVersion(r.Context(), ref)
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	empty(w)
}

func (a *API) revokeVersion(w http.ResponseWriter, r *http.Request) {
	ref, err := a.versionRef(r, registry.Write)
	if err == nil {
		err = a.svc.RevokeVersion(r.Context(), ref)
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	empty(w)
}

// ---- providers ----

func (a *API) providerRef(r *http.Request, need registry.Access) (*registry.Ref, error) {
	return a.svc.Provider(r.Context(), param(r, "registry"), param(r, "box"), param(r, "version"), param(r, "provider"), need)
}

func (a *API) listProviders(w http.ResponseWriter, r *http.Request) {
	ref, err := a.versionRef(r, registry.Read)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	vt, err := a.svc.Store.VersionTree(r.Context(), ref.Version.ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	p := page(r)
	start := min(p.Offset, len(vt.Providers))
	end := min(start+p.Limit, len(vt.Providers))
	out := make([]*Provider, 0, end-start)
	for _, pt := range vt.Providers[start:end] {
		out = append(out, toProvider(pt, expanded(r)))
	}
	ok(w, map[string]any{"providers": out, "pagination": pagination(p, len(out), end < len(vt.Providers))})
}

func (a *API) createProvider(w http.ResponseWriter, r *http.Request) {
	ref, err := a.versionRef(r, registry.Write)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	var in Provider
	if err := apiutil.DecodeJSON(r, &in); err != nil {
		writeErr(w, r, err)
		return
	}
	p, err := a.svc.CreateProvider(r.Context(), ref, in.Name)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	// Architectures may be sent along with the provider.
	pt := &store.ProviderTree{Provider: p}
	ref.Provider = p
	for _, ai := range in.Architectures {
		arch, err := a.svc.CreateArch(r.Context(), ref, archInput(ai))
		if err != nil {
			writeErr(w, r, err)
			return
		}
		pt.Architectures = append(pt.Architectures, arch)
	}
	ok(w, map[string]any{"provider": toProvider(pt, true)})
}

func (a *API) writeProvider(w http.ResponseWriter, r *http.Request, ref *registry.Ref, exp bool) {
	archs, _, err := a.svc.Store.ListArchitectures(r.Context(), ref.Provider.ID, store.Page{Limit: 1000})
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ok(w, map[string]any{"provider": toProvider(&store.ProviderTree{Provider: ref.Provider, Architectures: archs}, exp)})
}

func (a *API) readProvider(w http.ResponseWriter, r *http.Request) {
	ref, err := a.providerRef(r, registry.Read)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	a.writeProvider(w, r, ref, expanded(r))
}

func (a *API) updateProvider(w http.ResponseWriter, r *http.Request) {
	ref, err := a.providerRef(r, registry.Write)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	var in Provider
	if err := apiutil.DecodeJSON(r, &in); err != nil {
		writeErr(w, r, err)
		return
	}
	if err := a.svc.UpdateProvider(r.Context(), ref, in.Name); err != nil {
		writeErr(w, r, err)
		return
	}
	a.writeProvider(w, r, ref, false)
}

func (a *API) deleteProvider(w http.ResponseWriter, r *http.Request) {
	ref, err := a.providerRef(r, registry.Write)
	if err == nil {
		err = a.svc.DeleteProvider(r.Context(), ref)
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	empty(w)
}

// ---- architectures ----

func (a *API) archRef(r *http.Request, need registry.Access) (*registry.Ref, error) {
	return a.svc.Arch(r.Context(), param(r, "registry"), param(r, "box"), param(r, "version"), param(r, "provider"), param(r, "architecture"), need)
}

func archInput(in *Architecture) registry.ArchInput {
	ai := registry.ArchInput{Type: &in.ArchitectureType, Default: in.Default}
	if in.BoxData != nil {
		ai.DownloadURL, ai.Checksum, ai.ChecksumType = in.BoxData.DownloadURL, in.BoxData.Checksum, in.BoxData.ChecksumType
	}
	return ai
}

func (a *API) listArchitectures(w http.ResponseWriter, r *http.Request) {
	ref, err := a.providerRef(r, registry.Read)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	p := page(r)
	archs, more, err := a.svc.Store.ListArchitectures(r.Context(), ref.Provider.ID, p)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	out := make([]*Architecture, 0, len(archs))
	for _, ar := range archs {
		out = append(out, toArch(ar))
	}
	ok(w, map[string]any{"architectures": out, "pagination": pagination(p, len(out), more)})
}

func (a *API) createArchitecture(w http.ResponseWriter, r *http.Request) {
	ref, err := a.providerRef(r, registry.Write)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	var in Architecture
	if err := apiutil.DecodeJSON(r, &in); err != nil {
		writeErr(w, r, err)
		return
	}
	arch, err := a.svc.CreateArch(r.Context(), ref, archInput(&in))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ok(w, map[string]any{"architecture": toArch(arch)})
}

func (a *API) readArchitecture(w http.ResponseWriter, r *http.Request) {
	ref, err := a.archRef(r, registry.Read)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ok(w, map[string]any{"architecture": toArch(ref.Arch)})
}

func (a *API) updateArchitecture(w http.ResponseWriter, r *http.Request) {
	ref, err := a.archRef(r, registry.Write)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	var in Architecture
	if err := apiutil.DecodeJSON(r, &in); err != nil {
		writeErr(w, r, err)
		return
	}
	if err := a.svc.UpdateArch(r.Context(), ref, archInput(&in)); err != nil {
		writeErr(w, r, err)
		return
	}
	ok(w, map[string]any{"architecture": toArch(ref.Arch)})
}

func (a *API) deleteArchitecture(w http.ResponseWriter, r *http.Request) {
	ref, err := a.archRef(r, registry.Write)
	if err == nil {
		err = a.svc.DeleteArch(r.Context(), ref)
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	empty(w)
}

func (a *API) upload(w http.ResponseWriter, r *http.Request) {
	ref, err := a.archRef(r, registry.Write)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ok(w, map[string]any{"url": a.svc.UploadURL(ref)})
}

func (a *API) directUpload(w http.ResponseWriter, r *http.Request) {
	ref, err := a.archRef(r, registry.Write)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	base := a.svc.PublicURL + Prefix + "/registry/" + url.PathEscape(ref.Registry.Name) +
		"/box/" + url.PathEscape(ref.Box.Name) + "/version/" + url.PathEscape(ref.Version.Name) +
		"/provider/" + url.PathEscape(ref.Provider.Name) + "/architecture/" + url.PathEscape(ref.Arch.Type) +
		"/direct/complete/"
	du, err := a.svc.StartDirectUpload(r.Context(), ref, func(obj string) string { return base + url.PathEscape(obj) })
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ok(w, map[string]any{"url": du.URL, "callback": du.Callback, "object": du.Object})
}

func (a *API) completeDirectUpload(w http.ResponseWriter, r *http.Request) {
	ref, err := a.archRef(r, registry.Write)
	if err == nil {
		err = a.svc.CompleteDirectUpload(r.Context(), ref, param(r, "object"))
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	empty(w)
}

func (a *API) download(w http.ResponseWriter, r *http.Request) {
	ref, err := a.archRef(r, registry.Read)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	u, err := a.svc.DownloadURL(r.Context(), ref)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ct := ref.Arch.ChecksumType
	if ct == "" {
		ct = "none"
	}
	ok(w, map[string]any{"url": u, "checksum": ref.Arch.Checksum, "checksum_type": ct})
}

// ---- search ----

func (a *API) search(w http.ResponseWriter, r *http.Request) {
	off, lim := apiutil.PageFromQuery(r, "pagination.", 25)
	sp := store.SearchParams{
		Query:         r.URL.Query().Get("q"),
		Providers:     apiutil.QueryList(r, "providers"),
		Architectures: apiutil.QueryList(r, "architectures"),
		OrderBy:       apiutil.QueryList(r, "sort.order_by"),
		Page:          store.Page{Offset: off, Limit: lim},
	}
	entries, more, err := a.svc.Store.Search(r.Context(), sp)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	out := make([]*Index, 0, len(entries))
	for _, e := range entries {
		out = append(out, &Index{
			BoxName:            e.Box.Name,
			RegistryName:       e.Box.RegistryName,
			Description:        e.Box.Description,
			ShortDescription:   e.Box.ShortDescription,
			IsPrivate:          e.Box.IsPrivate,
			CreatedAt:          ts(e.Box.CreatedAt),
			UpdatedAt:          ts(e.Box.UpdatedAt),
			Downloads:          i64(e.Box.Downloads),
			CurrentVersionName: e.CurrentVersion,
			VersionUpdatedAt:   ts(e.VersionUpdatedAt),
			VersionDescription: e.VersionDesc,
			ProviderNames:      e.ProviderNames,
			ArchitectureTypes:  e.ArchitectureTypes,
			VCURL:              a.svc.PublicURL + "/" + e.Box.RegistryName + "/" + e.Box.Name,
		})
	}
	ok(w, map[string]any{"boxes": out, "pagination": pagination(sp.Page, len(out), more)})
}
