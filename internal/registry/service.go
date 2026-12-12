// Package registry implements the box registry operations shared by the
// HCP 2022-09-30 API, the legacy Vagrant Cloud v1/v2 API and the UI: lookup
// with access checks, create/update/delete down the tree, release/revoke,
// and uploads and downloads.
package registry

import (
	"context"
	"errors"
	"path"
	"strings"

	"github.com/darkn3rd/open-vagrant-registry/internal/auth"
	"github.com/darkn3rd/open-vagrant-registry/internal/storage"
	"github.com/darkn3rd/open-vagrant-registry/internal/store"
)

type Service struct {
	Store     *store.Store
	Storage   *storage.Storage
	PublicURL string
}

func New(st *store.Store, sg *storage.Storage, publicURL string) *Service {
	s := &Service{Store: st, Storage: sg, PublicURL: publicURL}
	sg.OnUploaded = s.markUploaded
	return s
}

// Access is what a caller wants to do with a resource.
type Access int

const (
	Read Access = iota
	Write
	Admin
)

var accessRole = map[Access]string{Read: store.RoleViewer, Write: store.RoleContributor, Admin: store.RoleAdmin}

// Ref is a resolved path down the registry tree; deeper fields are nil when
// the lookup stopped higher up.
type Ref struct {
	Registry *store.Registry
	Box      *store.Box
	Version  *store.Version
	Provider *store.Provider
	Arch     *store.Architecture
	// Role is the caller's role in the registry's project ("" for none).
	Role string
}

// Member reports whether the caller holds any role on the registry, which
// lets it see private boxes and unreleased versions.
func (r *Ref) Member() bool { return r.Role != "" }

// storagePrefix is the blob key prefix of the deepest resolved node.
func (r *Ref) storagePrefix() string {
	parts := []string{"registries", r.Registry.ID}
	if r.Box != nil {
		parts = append(parts, "boxes", r.Box.ID)
	}
	if r.Version != nil {
		parts = append(parts, "versions", r.Version.ID)
	}
	if r.Provider != nil {
		parts = append(parts, "providers", r.Provider.ID)
	}
	if r.Arch != nil {
		parts = append(parts, "architectures", r.Arch.ID)
	}
	return path.Join(parts...)
}

func (s *Service) role(ctx context.Context, reg *store.Registry) (string, error) {
	return auth.Role(ctx, s.Store, auth.FromContext(ctx), reg.OrganizationID, reg.ProjectID)
}

// check fails when the caller lacks need. Anonymous callers get
// Unauthenticated so clients know to send credentials.
func (s *Service) check(ctx context.Context, role string, need Access) error {
	if store.RoleAtLeast(role, accessRole[need]) {
		return nil
	}
	if auth.FromContext(ctx) == nil {
		return errf(CodeUnauthenticated, "authentication required")
	}
	return errf(CodeDenied, "permission denied")
}

// Registry resolves a registry. Reads of a deactivated registry need a role.
func (s *Service) Registry(ctx context.Context, name string, need Access) (*Ref, error) {
	reg, err := s.Store.GetRegistry(ctx, name)
	if err != nil {
		return nil, notFound(err, "registry %q not found", name)
	}
	role, err := s.role(ctx, reg)
	if err != nil {
		return nil, err
	}
	ref := &Ref{Registry: reg, Role: role}
	if need == Read && reg.Activated {
		return ref, nil
	}
	if need == Read && role == "" {
		return nil, errf(CodeNotFound, "registry %q not found", name)
	}
	return ref, s.check(ctx, role, need)
}

// Box resolves registry/box. Private boxes are hidden from non-members.
func (s *Service) Box(ctx context.Context, regName, boxName string, need Access) (*Ref, error) {
	ref, err := s.Registry(ctx, regName, Read)
	if err != nil {
		return nil, err
	}
	ref.Box, err = s.Store.GetBox(ctx, ref.Registry.ID, boxName)
	if err != nil {
		return nil, notFound(err, "box %s/%s not found", regName, boxName)
	}
	if need == Read {
		if ref.Box.IsPrivate && !ref.Member() {
			if auth.FromContext(ctx) == nil {
				return nil, errf(CodeUnauthenticated, "authentication required")
			}
			return nil, errf(CodeNotFound, "box %s/%s not found", regName, boxName)
		}
		return ref, nil
	}
	return ref, s.check(ctx, ref.Role, need)
}

// Version resolves registry/box/version. Unreleased versions are hidden
// from non-members.
func (s *Service) Version(ctx context.Context, regName, boxName, version string, need Access) (*Ref, error) {
	ref, err := s.Box(ctx, regName, boxName, need)
	if err != nil {
		return nil, err
	}
	ref.Version, err = s.Store.GetVersion(ctx, ref.Box.ID, version)
	if err == nil && need == Read && !ref.Member() && ref.Version.State == store.VersionUnreleased {
		err = store.ErrNotFound
	}
	if err != nil {
		return nil, notFound(err, "version %s of %s/%s not found", version, regName, boxName)
	}
	return ref, nil
}

func (s *Service) Provider(ctx context.Context, regName, boxName, version, provider string, need Access) (*Ref, error) {
	ref, err := s.Version(ctx, regName, boxName, version, need)
	if err != nil {
		return nil, err
	}
	ref.Provider, err = s.Store.GetProvider(ctx, ref.Version.ID, provider)
	if err != nil {
		return nil, notFound(err, "provider %s not found in %s/%s %s", provider, regName, boxName, version)
	}
	return ref, nil
}

func (s *Service) Arch(ctx context.Context, regName, boxName, version, provider, arch string, need Access) (*Ref, error) {
	ref, err := s.Provider(ctx, regName, boxName, version, provider, need)
	if err != nil {
		return nil, err
	}
	ref.Arch, err = s.Store.GetArchitecture(ctx, ref.Provider.ID, arch)
	if err != nil {
		return nil, notFound(err, "architecture %s not found for provider %s in %s/%s %s", arch, provider, regName, boxName, version)
	}
	return ref, nil
}

// VisibleTree is BoxTree with unreleased versions removed for non-members.
func (s *Service) VisibleTree(ctx context.Context, ref *Ref) ([]*store.VersionTree, error) {
	vs, err := s.Store.BoxTree(ctx, ref.Box.ID)
	if err != nil || ref.Member() {
		return vs, err
	}
	out := vs[:0]
	for _, v := range vs {
		if v.State != store.VersionUnreleased {
			out = append(out, v)
		}
	}
	return out, nil
}

// ---- registries ----

func (s *Service) CreateRegistry(ctx context.Context, orgID, projectID, name, description string) (*store.Registry, error) {
	if err := validRegistryName(name); err != nil {
		return nil, err
	}
	if orgID == "" || projectID == "" {
		return nil, errf(CodeInvalid, "location.organization_id and location.project_id are required")
	}
	proj, err := s.Store.GetProject(ctx, projectID)
	if err != nil || proj.OrganizationID != orgID {
		return nil, errf(CodeNotFound, "project %s not found in organization %s", projectID, orgID)
	}
	role, err := auth.Role(ctx, s.Store, auth.FromContext(ctx), orgID, projectID)
	if err != nil {
		return nil, err
	}
	if err := s.check(ctx, role, Admin); err != nil {
		return nil, err
	}
	r := &store.Registry{Name: name, OrganizationID: orgID, ProjectID: projectID, Description: description}
	if err := s.Store.CreateRegistry(ctx, r); err != nil {
		return nil, conflict(err, "registry name %q is already taken", name)
	}
	return r, nil
}

// ListRegistries lists registries of a project (or of the whole
// organization when projectID is empty) that the caller can see.
func (s *Service) ListRegistries(ctx context.Context, orgID, projectID string, p store.Page) ([]*store.Registry, bool, error) {
	if orgID == "" {
		return nil, false, errf(CodeInvalid, "location.organization_id is required")
	}
	role, err := auth.Role(ctx, s.Store, auth.FromContext(ctx), orgID, projectID)
	if err != nil {
		return nil, false, err
	}
	if role == "" && projectID == "" {
		// A project-scoped service principal may still list its project.
		if pr := auth.FromContext(ctx); pr != nil && pr.ServicePrincipal != nil && pr.ServicePrincipal.OrganizationID == orgID {
			projectID, role = pr.ServicePrincipal.ProjectID, pr.ServicePrincipal.Role
		}
	}
	if err := s.check(ctx, role, Read); err != nil {
		return nil, false, err
	}
	return s.Store.ListRegistries(ctx, orgID, projectID, p)
}

func (s *Service) UpdateRegistry(ctx context.Context, ref *Ref, description *string) error {
	if description != nil {
		ref.Registry.Description = *description
	}
	return s.Store.UpdateRegistry(ctx, ref.Registry)
}

func (s *Service) SetRegistryActivated(ctx context.Context, ref *Ref, on bool) error {
	ref.Registry.Activated = on
	return s.Store.UpdateRegistry(ctx, ref.Registry)
}

func (s *Service) DeleteRegistry(ctx context.Context, ref *Ref) error {
	if err := s.Store.DeleteRegistry(ctx, ref.Registry.ID); err != nil {
		return err
	}
	s.Storage.DeletePrefix(context.WithoutCancel(ctx), ref.storagePrefix())
	return nil
}

// ---- boxes ----

type BoxInput struct {
	Name             string
	ShortDescription *string
	Description      *string
	IsPrivate        *bool
}

func (s *Service) CreateBox(ctx context.Context, ref *Ref, in BoxInput) (*store.Box, error) {
	if err := validBoxName(in.Name); err != nil {
		return nil, err
	}
	b := &store.Box{RegistryID: ref.Registry.ID, RegistryName: ref.Registry.Name, Name: in.Name}
	applyBox(b, in)
	if err := s.Store.CreateBox(ctx, b); err != nil {
		return nil, conflict(err, "box %s/%s already exists", ref.Registry.Name, in.Name)
	}
	return b, nil
}

func applyBox(b *store.Box, in BoxInput) {
	if in.ShortDescription != nil {
		b.ShortDescription = *in.ShortDescription
	}
	if in.Description != nil {
		b.Description = *in.Description
	}
	if in.IsPrivate != nil {
		b.IsPrivate = *in.IsPrivate
	}
}

func (s *Service) UpdateBox(ctx context.Context, ref *Ref, in BoxInput) error {
	applyBox(ref.Box, in)
	return s.Store.UpdateBox(ctx, ref.Box)
}

func (s *Service) DeleteBox(ctx context.Context, ref *Ref) error {
	if err := s.Store.DeleteBox(ctx, ref.Box.ID); err != nil {
		return err
	}
	s.Storage.DeletePrefix(context.WithoutCancel(ctx), ref.storagePrefix())
	return nil
}

// ---- versions ----

func (s *Service) CreateVersion(ctx context.Context, ref *Ref, name, description string) (*store.Version, error) {
	if err := validVersion(name); err != nil {
		return nil, err
	}
	v := &store.Version{BoxID: ref.Box.ID, Name: name, Description: description}
	if err := s.Store.CreateVersion(ctx, v); err != nil {
		return nil, conflict(err, "version %s already exists", name)
	}
	return v, nil
}

func (s *Service) UpdateVersion(ctx context.Context, ref *Ref, name, description *string) error {
	if name != nil && *name != "" && *name != ref.Version.Name {
		if err := validVersion(*name); err != nil {
			return err
		}
		ref.Version.Name = *name
	}
	if description != nil {
		ref.Version.Description = *description
	}
	return conflict(s.Store.UpdateVersion(ctx, ref.Version), "version %s already exists", ref.Version.Name)
}

// ReleaseVersion requires at least one provider architecture with a box
// file, as Vagrant Cloud did.
func (s *Service) ReleaseVersion(ctx context.Context, ref *Ref) error {
	if ref.Version.State == store.VersionActive {
		return errf(CodePrecondition, "version %s is already released", ref.Version.Name)
	}
	vt, err := s.Store.VersionTree(ctx, ref.Version.ID)
	if err != nil {
		return err
	}
	ready := false
	for _, p := range vt.Providers {
		for _, a := range p.Architectures {
			if a.Hosted() || a.DownloadURL != "" {
				ready = true
			}
		}
	}
	if !ready {
		return errf(CodePrecondition, "version %s has no provider with an uploaded box or download URL", ref.Version.Name)
	}
	return s.Store.SetVersionState(ctx, ref.Version, store.VersionActive)
}

func (s *Service) RevokeVersion(ctx context.Context, ref *Ref) error {
	if ref.Version.State != store.VersionActive {
		return errf(CodePrecondition, "only released versions can be revoked")
	}
	return s.Store.SetVersionState(ctx, ref.Version, store.VersionRevoked)
}

func (s *Service) DeleteVersion(ctx context.Context, ref *Ref) error {
	if err := s.Store.DeleteVersion(ctx, ref.Version.ID); err != nil {
		return err
	}
	s.Storage.DeletePrefix(context.WithoutCancel(ctx), ref.storagePrefix())
	return nil
}

// ---- providers ----

func (s *Service) CreateProvider(ctx context.Context, ref *Ref, name string) (*store.Provider, error) {
	if err := validProvider(name); err != nil {
		return nil, err
	}
	p := &store.Provider{VersionID: ref.Version.ID, Name: name}
	if err := s.Store.CreateProvider(ctx, p); err != nil {
		return nil, conflict(err, "provider %s already exists", name)
	}
	return p, nil
}

func (s *Service) UpdateProvider(ctx context.Context, ref *Ref, name string) error {
	if name != "" && name != ref.Provider.Name {
		if err := validProvider(name); err != nil {
			return err
		}
		ref.Provider.Name = name
	}
	return conflict(s.Store.UpdateProvider(ctx, ref.Provider), "provider %s already exists", name)
}

func (s *Service) DeleteProvider(ctx context.Context, ref *Ref) error {
	if err := s.Store.DeleteProvider(ctx, ref.Provider.ID); err != nil {
		return err
	}
	s.Storage.DeletePrefix(context.WithoutCancel(ctx), ref.storagePrefix())
	return nil
}

// ---- architectures ----

type ArchInput struct {
	Type         *string
	Default      *bool
	DownloadURL  *string
	Checksum     *string
	ChecksumType *string
}

func (s *Service) applyArch(a *store.Architecture, in ArchInput) error {
	if in.Type != nil && *in.Type != "" {
		if err := validArch(*in.Type); err != nil {
			return err
		}
		a.Type = *in.Type
	}
	if in.Default != nil {
		a.Default = *in.Default
	}
	if in.DownloadURL != nil {
		u := strings.TrimSpace(*in.DownloadURL)
		if u != "" && !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
			return errf(CodeInvalid, "download_url must be an http(s) URL")
		}
		a.DownloadURL = u
	}
	if in.Checksum != nil {
		a.Checksum = strings.TrimSpace(*in.Checksum)
	}
	if in.ChecksumType != nil {
		ct, err := NormChecksumType(*in.ChecksumType)
		if err != nil {
			return err
		}
		a.ChecksumType = ct
	}
	if a.Checksum != "" && a.ChecksumType == "" {
		return errf(CodeInvalid, "checksum_type is required with a checksum")
	}
	return nil
}

func (s *Service) CreateArch(ctx context.Context, ref *Ref, in ArchInput) (*store.Architecture, error) {
	a := &store.Architecture{ProviderID: ref.Provider.ID}
	if err := s.applyArch(a, in); err != nil {
		return nil, err
	}
	if a.Type == "" {
		return nil, errf(CodeInvalid, "architecture_type is required")
	}
	if err := s.Store.CreateArchitecture(ctx, a); err != nil {
		return nil, conflict(err, "architecture %s already exists for provider %s", a.Type, ref.Provider.Name)
	}
	return a, nil
}

// UpdateArch applies in. Setting a download URL on a hosted box drops the
// uploaded file.
func (s *Service) UpdateArch(ctx context.Context, ref *Ref, in ArchInput) error {
	a := ref.Arch
	oldKey := a.ObjectKey
	if err := s.applyArch(a, in); err != nil {
		return err
	}
	if in.DownloadURL != nil && a.DownloadURL != "" {
		a.ObjectKey, a.Size = "", 0
	}
	if err := s.Store.UpdateArchitecture(ctx, a); err != nil {
		return conflict(err, "architecture %s already exists for provider %s", a.Type, ref.Provider.Name)
	}
	if oldKey != "" && a.ObjectKey != oldKey {
		s.Storage.Delete(context.WithoutCancel(ctx), oldKey)
	}
	return nil
}

func (s *Service) DeleteArch(ctx context.Context, ref *Ref) error {
	if err := s.Store.DeleteArchitecture(ctx, ref.Arch.ID); err != nil {
		return err
	}
	s.Storage.DeletePrefix(context.WithoutCancel(ctx), ref.storagePrefix())
	return nil
}

// ---- transfers ----

// UploadURL returns a one-shot URL on this server for PUTting the box file.
func (s *Service) UploadURL(ref *Ref) string {
	key := storage.ObjectKey(ref.storagePrefix(), "upload")
	return s.Storage.UploadURL(key, ref.Arch.ID)
}

type DirectUpload struct {
	URL      string
	Object   string
	Callback string
}

// StartDirectUpload returns a URL straight to storage (when the backend
// supports it) plus the callback the client must PUT when done.
func (s *Service) StartDirectUpload(ctx context.Context, ref *Ref, callback func(object string) string) (*DirectUpload, error) {
	key := storage.ObjectKey(ref.storagePrefix(), "direct")
	u, err := s.Storage.DirectUploadURL(ctx, key)
	if err != nil {
		return nil, err
	}
	ref.Arch.PendingObject = key
	if err := s.Store.UpdateArchitecture(ctx, ref.Arch); err != nil {
		return nil, err
	}
	obj := path.Base(key)
	return &DirectUpload{URL: u, Object: obj, Callback: callback(obj)}, nil
}

// CompleteDirectUpload marks the pending object as the box file.
func (s *Service) CompleteDirectUpload(ctx context.Context, ref *Ref, object string) error {
	a := ref.Arch
	if a.PendingObject == "" || (object != "" && path.Base(a.PendingObject) != object) {
		return errf(CodePrecondition, "no pending upload %q for this architecture", object)
	}
	size, err := s.Storage.Size(ctx, a.PendingObject)
	if errors.Is(err, storage.ErrNotFound) {
		return errf(CodePrecondition, "upload %q has not been received yet", object)
	}
	if err != nil {
		return err
	}
	return s.setHosted(ctx, a, a.PendingObject, size)
}

func (s *Service) markUploaded(ctx context.Context, archID, key string, size int64) error {
	a, err := s.Store.GetArchitectureByID(ctx, archID)
	if err != nil {
		return err
	}
	return s.setHosted(ctx, a, key, size)
}

func (s *Service) setHosted(ctx context.Context, a *store.Architecture, key string, size int64) error {
	old := a.ObjectKey
	a.ObjectKey, a.Size, a.PendingObject, a.DownloadURL = key, size, "", ""
	if err := s.Store.UpdateArchitecture(ctx, a); err != nil {
		return err
	}
	if old != "" && old != key {
		s.Storage.Delete(context.WithoutCancel(ctx), old)
	}
	return nil
}

// DownloadURL returns where to fetch the box and counts the download.
func (s *Service) DownloadURL(ctx context.Context, ref *Ref) (string, error) {
	a := ref.Arch
	var u string
	switch {
	case a.Hosted():
		var err error
		if u, err = s.Storage.DownloadURL(ctx, a.ObjectKey); err != nil {
			return "", err
		}
	case a.DownloadURL != "":
		u = a.DownloadURL
	default:
		return "", errf(CodePrecondition, "no box file has been uploaded for this architecture")
	}
	if err := s.Store.IncrementDownloads(ctx, ref.Box.ID); err != nil {
		return "", err
	}
	return u, nil
}
