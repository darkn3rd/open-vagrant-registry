// Package mgmt is this server's own API for what the HCP Vagrant API
// leaves to other HCP services: the current user, organizations, projects,
// members and service principals. The UI uses it.
package mgmt

import (
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/darkn3rd/open-vagrant-registry/internal/api/apiutil"
	"github.com/darkn3rd/open-vagrant-registry/internal/auth"
	"github.com/darkn3rd/open-vagrant-registry/internal/registry"
	"github.com/darkn3rd/open-vagrant-registry/internal/store"
)

const Prefix = "/ovr/v1"

type API struct {
	st          *store.Store
	oidcEnabled bool
}

func New(st *store.Store, oidcEnabled bool) *API { return &API{st: st, oidcEnabled: oidcEnabled} }

func (a *API) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/me", a.me)
	r.Get("/organizations", a.listOrgs)
	r.Post("/organizations", a.createOrg)
	r.Route("/organizations/{org}", func(r chi.Router) {
		r.Get("/", a.getOrg)
		r.Get("/projects", a.listProjects)
		r.Post("/projects", a.createProject)
		r.Delete("/projects/{project}", a.deleteProject)
		r.Get("/members", a.listMembers)
		r.Put("/members", a.setMember)
		r.Delete("/members/{user}", a.removeMember)
		r.Get("/service-principals", a.listSPs)
		r.Post("/service-principals", a.createSP)
		r.Delete("/service-principals/{sp}", a.deleteSP)
		r.Get("/service-principals/{sp}/keys", a.listKeys)
		r.Post("/service-principals/{sp}/keys", a.createKey)
		r.Delete("/service-principals/{sp}/keys/{key}", a.deleteKey)
	})
	return r
}

func writeErr(w http.ResponseWriter, r *http.Request, err error) {
	status, msg := apiutil.HTTPStatus(r, err)
	apiutil.WriteJSON(w, status, map[string]any{"code": status, "message": msg})
}

func ok(w http.ResponseWriter, v any) { apiutil.WriteJSON(w, http.StatusOK, v) }

func errOf(c registry.Code, msg string) error { return &registry.Error{Code: c, Msg: msg} }

func ts(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// me describes the caller, including whether login is available at all.
func (a *API) me(w http.ResponseWriter, r *http.Request) {
	p := auth.FromContext(r.Context())
	out := map[string]any{"authenticated": p != nil, "login_enabled": a.oidcEnabled}
	if p != nil && p.User != nil {
		out["user"] = map[string]any{"id": p.User.ID, "email": p.User.Email, "name": p.User.Name}
	}
	if p != nil && p.ServicePrincipal != nil {
		out["service_principal"] = spJSON(p.ServicePrincipal)
	}
	ok(w, out)
}

// requireUser: organization management is for people, not service
// principals.
func requireUser(r *http.Request) (*store.User, error) {
	p := auth.FromContext(r.Context())
	if p == nil {
		return nil, errOf(registry.CodeUnauthenticated, "authentication required")
	}
	if p.User == nil {
		return nil, errOf(registry.CodeDenied, "service principals cannot manage organizations")
	}
	return p.User, nil
}

// orgRole loads the organization in the path and checks the caller's role.
func (a *API) orgRole(r *http.Request, need string) (*store.Organization, string, error) {
	org, err := a.st.GetOrganization(r.Context(), chi.URLParam(r, "org"))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, "", errOf(registry.CodeNotFound, "organization not found")
		}
		return nil, "", err
	}
	p := auth.FromContext(r.Context())
	if p == nil {
		return nil, "", errOf(registry.CodeUnauthenticated, "authentication required")
	}
	role, err := auth.Role(r.Context(), a.st, p, org.ID, "")
	if err != nil {
		return nil, "", err
	}
	if role == "" && p.ServicePrincipal != nil && p.ServicePrincipal.OrganizationID == org.ID {
		role = store.RoleViewer
	}
	if !store.RoleAtLeast(role, need) {
		if role == "" {
			return nil, "", errOf(registry.CodeNotFound, "organization not found")
		}
		return nil, "", errOf(registry.CodeDenied, "requires the "+need+" role")
	}
	return org, role, nil
}

func orgJSON(o *store.Organization, role string) map[string]any {
	return map[string]any{"id": o.ID, "name": o.Name, "role": role, "created_at": ts(o.CreatedAt)}
}

func (a *API) listOrgs(w http.ResponseWriter, r *http.Request) {
	u, err := requireUser(r)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	orgs, err := a.st.ListUserOrganizations(r.Context(), u.ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	out := []any{}
	for _, o := range orgs {
		out = append(out, orgJSON(o.Organization, o.Role))
	}
	ok(w, map[string]any{"organizations": out})
}

// createOrg makes the caller owner and adds a default project.
func (a *API) createOrg(w http.ResponseWriter, r *http.Request) {
	u, err := requireUser(r)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	var in struct{ Name string }
	if err := apiutil.DecodeJSON(r, &in); err != nil {
		writeErr(w, r, err)
		return
	}
	if err := registry.ValidOrgName(in.Name); err != nil {
		writeErr(w, r, err)
		return
	}
	org, err := a.st.CreateOrganization(r.Context(), in.Name)
	if errors.Is(err, store.ErrConflict) {
		err = errOf(registry.CodeConflict, "organization name is taken")
	}
	if err == nil {
		err = a.st.SetMembership(r.Context(), org.ID, u.ID, store.RoleOwner)
	}
	if err == nil {
		_, err = a.st.CreateProject(r.Context(), org.ID, "default-project", "")
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ok(w, map[string]any{"organization": orgJSON(org, store.RoleOwner)})
}

func (a *API) getOrg(w http.ResponseWriter, r *http.Request) {
	org, role, err := a.orgRole(r, store.RoleViewer)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ok(w, map[string]any{"organization": orgJSON(org, role)})
}

func projectJSON(p *store.Project) map[string]any {
	return map[string]any{"id": p.ID, "organization_id": p.OrganizationID, "name": p.Name, "description": p.Description, "created_at": ts(p.CreatedAt)}
}

func (a *API) listProjects(w http.ResponseWriter, r *http.Request) {
	org, _, err := a.orgRole(r, store.RoleViewer)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ps, err := a.st.ListProjects(r.Context(), org.ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	out := []any{}
	for _, p := range ps {
		out = append(out, projectJSON(p))
	}
	ok(w, map[string]any{"projects": out})
}

func (a *API) createProject(w http.ResponseWriter, r *http.Request) {
	org, _, err := a.orgRole(r, store.RoleAdmin)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	var in struct{ Name, Description string }
	if err := apiutil.DecodeJSON(r, &in); err != nil {
		writeErr(w, r, err)
		return
	}
	if err := registry.ValidOrgName(in.Name); err != nil {
		writeErr(w, r, err)
		return
	}
	p, err := a.st.CreateProject(r.Context(), org.ID, in.Name, in.Description)
	if errors.Is(err, store.ErrConflict) {
		err = errOf(registry.CodeConflict, "a project with that name exists")
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ok(w, map[string]any{"project": projectJSON(p)})
}

func (a *API) deleteProject(w http.ResponseWriter, r *http.Request) {
	org, _, err := a.orgRole(r, store.RoleOwner)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	p, err := a.st.GetProject(r.Context(), chi.URLParam(r, "project"))
	if err != nil || p.OrganizationID != org.ID {
		writeErr(w, r, errOf(registry.CodeNotFound, "project not found"))
		return
	}
	regs, _, err := a.st.ListRegistries(r.Context(), org.ID, p.ID, store.Page{Limit: 1})
	if err == nil && len(regs) > 0 {
		err = errOf(registry.CodePrecondition, "delete the project's registries first")
	}
	if err == nil {
		err = a.st.DeleteProject(r.Context(), p.ID)
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ok(w, map[string]any{})
}

func (a *API) listMembers(w http.ResponseWriter, r *http.Request) {
	org, _, err := a.orgRole(r, store.RoleViewer)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ms, err := a.st.ListMembers(r.Context(), org.ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	out := []any{}
	for _, m := range ms {
		out = append(out, map[string]any{"user_id": m.User.ID, "email": m.User.Email, "name": m.User.Name, "role": m.Role})
	}
	ok(w, map[string]any{"members": out})
}

// setMember grants a role to a user who has logged in at least once.
// Only owners can grant or hold the owner role.
func (a *API) setMember(w http.ResponseWriter, r *http.Request) {
	org, role, err := a.orgRole(r, store.RoleAdmin)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	var in struct{ Email, Role string }
	if err := apiutil.DecodeJSON(r, &in); err != nil {
		writeErr(w, r, err)
		return
	}
	if !store.ValidRole(in.Role) {
		writeErr(w, r, errOf(registry.CodeInvalid, "role must be owner, admin, contributor or viewer"))
		return
	}
	if in.Role == store.RoleOwner && role != store.RoleOwner {
		writeErr(w, r, errOf(registry.CodeDenied, "only owners can grant the owner role"))
		return
	}
	u, err := a.st.GetUserByEmail(r.Context(), in.Email)
	if err != nil {
		writeErr(w, r, errOf(registry.CodeNotFound, "no user with that email has logged in yet"))
		return
	}
	if cur, _ := a.st.MembershipRole(r.Context(), org.ID, u.ID); cur == store.RoleOwner && role != store.RoleOwner {
		writeErr(w, r, errOf(registry.CodeDenied, "only owners can change an owner's role"))
		return
	}
	if err := a.st.SetMembership(r.Context(), org.ID, u.ID, in.Role); err != nil {
		writeErr(w, r, err)
		return
	}
	ok(w, map[string]any{"user_id": u.ID, "email": u.Email, "role": in.Role})
}

func (a *API) removeMember(w http.ResponseWriter, r *http.Request) {
	org, role, err := a.orgRole(r, store.RoleAdmin)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	uid := chi.URLParam(r, "user")
	cur, err := a.st.MembershipRole(r.Context(), org.ID, uid)
	if err == nil && cur == store.RoleOwner {
		if role != store.RoleOwner {
			err = errOf(registry.CodeDenied, "only owners can remove an owner")
		} else if n := a.countOwners(r, org.ID); n <= 1 {
			err = errOf(registry.CodePrecondition, "an organization needs at least one owner")
		}
	}
	if err == nil {
		err = a.st.RemoveMembership(r.Context(), org.ID, uid)
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ok(w, map[string]any{})
}

func (a *API) countOwners(r *http.Request, orgID string) int {
	ms, _ := a.st.ListMembers(r.Context(), orgID)
	n := 0
	for _, m := range ms {
		if m.Role == store.RoleOwner {
			n++
		}
	}
	return n
}

func spJSON(sp *store.ServicePrincipal) map[string]any {
	return map[string]any{"id": sp.ID, "organization_id": sp.OrganizationID, "project_id": sp.ProjectID, "name": sp.Name, "role": sp.Role, "created_at": ts(sp.CreatedAt)}
}

func (a *API) listSPs(w http.ResponseWriter, r *http.Request) {
	org, _, err := a.orgRole(r, store.RoleAdmin)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	sps, err := a.st.ListServicePrincipals(r.Context(), org.ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	out := []any{}
	for _, sp := range sps {
		out = append(out, spJSON(sp))
	}
	ok(w, map[string]any{"service_principals": out})
}

// createSP creates a service principal and its first key. The secret is
// returned only here.
func (a *API) createSP(w http.ResponseWriter, r *http.Request) {
	org, role, err := a.orgRole(r, store.RoleAdmin)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	var in struct {
		Name      string
		Role      string
		ProjectID string `json:"project_id"`
	}
	if err := apiutil.DecodeJSON(r, &in); err != nil {
		writeErr(w, r, err)
		return
	}
	if err := registry.ValidOrgName(in.Name); err != nil {
		writeErr(w, r, err)
		return
	}
	if in.Role == "" {
		in.Role = store.RoleContributor
	}
	if !store.ValidRole(in.Role) || in.Role == store.RoleOwner || !store.RoleAtLeast(role, in.Role) {
		writeErr(w, r, errOf(registry.CodeInvalid, "role must be admin, contributor or viewer, and no higher than your own"))
		return
	}
	if in.ProjectID != "" {
		if p, err := a.st.GetProject(r.Context(), in.ProjectID); err != nil || p.OrganizationID != org.ID {
			writeErr(w, r, errOf(registry.CodeNotFound, "project not found"))
			return
		}
	}
	sp := &store.ServicePrincipal{OrganizationID: org.ID, ProjectID: in.ProjectID, Name: in.Name, Role: in.Role}
	err = a.st.CreateServicePrincipal(r.Context(), sp)
	if errors.Is(err, store.ErrConflict) {
		err = errOf(registry.CodeConflict, "a service principal with that name exists")
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	k, secret, err := a.st.CreateServicePrincipalKey(r.Context(), sp.ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ok(w, map[string]any{"service_principal": spJSON(sp), "key": keyJSON(k, secret)})
}

func (a *API) spInOrg(r *http.Request) (*store.ServicePrincipal, error) {
	org, _, err := a.orgRole(r, store.RoleAdmin)
	if err != nil {
		return nil, err
	}
	sp, err := a.st.GetServicePrincipal(r.Context(), chi.URLParam(r, "sp"))
	if err != nil || sp.OrganizationID != org.ID {
		return nil, errOf(registry.CodeNotFound, "service principal not found")
	}
	return sp, nil
}

func (a *API) deleteSP(w http.ResponseWriter, r *http.Request) {
	sp, err := a.spInOrg(r)
	if err == nil {
		err = a.st.DeleteServicePrincipal(r.Context(), sp.ID)
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ok(w, map[string]any{})
}

func keyJSON(k *store.ServicePrincipalKey, secret string) map[string]any {
	out := map[string]any{"id": k.ID, "client_id": k.ClientID, "created_at": ts(k.CreatedAt)}
	if secret != "" {
		out["client_secret"] = secret
	}
	return out
}

func (a *API) listKeys(w http.ResponseWriter, r *http.Request) {
	sp, err := a.spInOrg(r)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ks, err := a.st.ListServicePrincipalKeys(r.Context(), sp.ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	out := []any{}
	for _, k := range ks {
		out = append(out, keyJSON(k, ""))
	}
	ok(w, map[string]any{"keys": out})
}

func (a *API) createKey(w http.ResponseWriter, r *http.Request) {
	sp, err := a.spInOrg(r)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	k, secret, err := a.st.CreateServicePrincipalKey(r.Context(), sp.ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ok(w, map[string]any{"key": keyJSON(k, secret)})
}

func (a *API) deleteKey(w http.ResponseWriter, r *http.Request) {
	sp, err := a.spInOrg(r)
	if err == nil {
		err = a.st.DeleteServicePrincipalKey(r.Context(), sp.ID, chi.URLParam(r, "key"))
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ok(w, map[string]any{})
}
