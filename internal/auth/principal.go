// Package auth identifies callers (OIDC sessions, bearer tokens, OIDC JWTs)
// and answers what role they hold in an organization or project.
package auth

import (
	"context"

	"github.com/darkn3rd/open-vagrant-registry/internal/store"
)

// Principal is an authenticated caller: a user or a service principal.
type Principal struct {
	User             *store.User
	ServicePrincipal *store.ServicePrincipal
}

func (p *Principal) DisplayName() string {
	switch {
	case p == nil:
		return "anonymous"
	case p.User != nil && p.User.Email != "":
		return p.User.Email
	case p.User != nil:
		return p.User.Name
	default:
		return "service-principal:" + p.ServicePrincipal.Name
	}
}

type ctxKey struct{}

func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, ctxKey{}, p)
}

// FromContext returns nil for anonymous callers.
func FromContext(ctx context.Context) *Principal {
	p, _ := ctx.Value(ctxKey{}).(*Principal)
	return p
}

// Role returns the principal's role for a resource in orgID / projectID, or
// "" when it has none. A service principal scoped to a project has no role
// in the organization's other projects.
func Role(ctx context.Context, st *store.Store, p *Principal, orgID, projectID string) (string, error) {
	switch {
	case p == nil:
		return "", nil
	case p.User != nil:
		return st.MembershipRole(ctx, orgID, p.User.ID)
	case p.ServicePrincipal != nil:
		sp := p.ServicePrincipal
		if sp.OrganizationID != orgID {
			return "", nil
		}
		if sp.ProjectID != "" && projectID != "" && sp.ProjectID != projectID {
			return "", nil
		}
		if sp.ProjectID != "" && projectID == "" {
			// Project-scoped principals get no organization-wide rights.
			return "", nil
		}
		return sp.Role, nil
	}
	return "", nil
}
