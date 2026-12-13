package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/darkn3rd/open-vagrant-registry/internal/config"
	"github.com/darkn3rd/open-vagrant-registry/internal/store"
)

type env struct {
	t     *testing.T
	srv   *httptest.Server
	s     *Server
	token string
}

func newEnv(t *testing.T, proxy bool) *env {
	t.Helper()
	dir := t.TempDir()
	e := &env{t: t}
	// The public URL is only known once the listener exists, so start the
	// listener with a handler that delegates.
	var h http.Handler
	e.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { h.ServeHTTP(w, r) }))
	t.Cleanup(e.srv.Close)
	cfg := config.Config{
		PublicURL:        e.srv.URL,
		DatabaseURL:      testDatabaseURL(t, dir),
		StorageURL:       testStorageURL(t, dir),
		StorageProxy:     proxy,
		SignedURLTTL:     time.Hour,
		BootstrapOrg:     "default-org",
		BootstrapProject: "default-project",
		AccessTokenTTL:   time.Hour,
		SessionTTL:       time.Hour,
		Metrics:          true,
	}
	s, err := Open(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	e.s, h = s, s.Handler()

	sp := &store.ServicePrincipal{OrganizationID: s.BootstrapOrg.ID, Name: "ci", Role: store.RoleAdmin}
	if err := s.Store.CreateServicePrincipal(context.Background(), sp); err != nil {
		t.Fatal(err)
	}
	k, secret, err := s.Store.CreateServicePrincipalKey(context.Background(), sp.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Exchange the key the way the oauth2 gem does: HTTP basic auth.
	req, _ := http.NewRequest("POST", e.srv.URL+"/oauth2/token", strings.NewReader("grant_type=client_credentials"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(k.ClientID, secret)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	json.NewDecoder(resp.Body).Decode(&tok)
	resp.Body.Close()
	if tok.AccessToken == "" {
		t.Fatalf("token exchange failed: %d", resp.StatusCode)
	}
	e.token = tok.AccessToken
	return e
}

// do sends a request; auth adds the bearer token. It returns the status and
// decoded JSON body (nil when the body is not JSON).
func (e *env) do(method, path string, body any, auth bool) (int, map[string]any) {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	u := path
	if !strings.HasPrefix(u, "http") {
		u = e.srv.URL + path
	}
	req, _ := http.NewRequest(method, u, rd)
	req.Header.Set("Accept", "application/json")
	if auth {
		req.Header.Set("Authorization", "Bearer "+e.token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func (e *env) must(want int, method, path string, body any) map[string]any {
	e.t.Helper()
	got, out := e.do(method, path, body, true)
	if got != want {
		e.t.Fatalf("%s %s: status %d, want %d: %v", method, path, got, want, out)
	}
	return out
}

func put(t *testing.T, u string, data []byte) {
	t.Helper()
	req, _ := http.NewRequest("PUT", u, bytes.NewReader(data))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("PUT upload: %d", resp.StatusCode)
	}
}

func get(t *testing.T, u string) []byte {
	t.Helper()
	resp, err := http.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("GET %s: %d", u, resp.StatusCode)
	}
	b, _ := io.ReadAll(resp.Body)
	return b
}

const hcpBase = "/vagrant/2022-09-30"

func TestHCPFlow(t *testing.T) {
	e := newEnv(t, false)
	loc := map[string]any{"organization_id": e.s.BootstrapOrg.ID, "project_id": e.s.BootstrapProject.ID}

	e.must(400, "POST", hcpBase+"/registries", map[string]any{"name": "No_Caps", "location": loc})
	e.must(200, "POST", hcpBase+"/registries", map[string]any{"name": "acme", "description": "Acme *boxes*", "location": loc})
	e.must(409, "POST", hcpBase+"/registries", map[string]any{"name": "acme", "location": loc})
	out := e.must(200, "GET", hcpBase+"/registries?location.organization_id="+e.s.BootstrapOrg.ID, nil)
	if n := len(out["registries"].([]any)); n != 1 {
		t.Fatalf("registries: %d", n)
	}

	r := hcpBase + "/registry/acme"
	e.must(200, "POST", r+"/boxes", map[string]any{"name": "ubuntu", "short_description": "Ubuntu"})
	out = e.must(200, "GET", r+"/box/ubuntu", nil)
	if st := out["box"].(map[string]any)["state"]; st != "NO_VERSIONS" {
		t.Fatalf("state %v", st)
	}
	e.must(200, "POST", r+"/box/ubuntu/versions", map[string]any{"name": "1.0.0", "description": "first"})
	v := r + "/box/ubuntu/version/1.0.0"
	e.must(412-12, "PUT", v+"/release", nil) // nothing to release yet: 400 FAILED_PRECONDITION
	e.must(200, "POST", v+"/providers", map[string]any{"name": "virtualbox"})
	a := v + "/provider/virtualbox/architecture/amd64"
	e.must(200, "POST", v+"/provider/virtualbox/architectures", map[string]any{
		"architecture_type": "amd64", "box_data": map[string]any{"checksum": "abc", "checksum_type": "SHA256"},
	})

	// Proxied upload.
	up := e.must(200, "GET", a+"/upload", nil)
	put(t, up["url"].(string), []byte("box-bytes-1"))
	out = e.must(200, "GET", a, nil)
	if sz := out["architecture"].(map[string]any)["box_data"].(map[string]any)["size"]; sz != "11" {
		t.Fatalf("size %v", sz)
	}

	// Direct upload replaces it; local storage falls back to proxy URLs.
	du := e.must(200, "GET", a+"/direct/upload", nil)
	put(t, du["url"].(string), []byte("box-bytes-22"))
	cb, _ := url.Parse(du["callback"].(string))
	e.must(200, "PUT", cb.Path, nil)

	// Anonymous users cannot see the unreleased version.
	if st, _ := e.do("GET", v, nil, false); st != 404 {
		t.Fatalf("anonymous unreleased version: %d", st)
	}
	e.must(200, "PUT", v+"/release", nil)
	if st, _ := e.do("GET", v, nil, false); st != 200 {
		t.Fatalf("anonymous released version: %d", st)
	}

	dl := e.must(200, "GET", a+"/download", nil)
	if got := string(get(t, dl["url"].(string))); got != "box-bytes-22" {
		t.Fatalf("download got %q", got)
	}
	out = e.must(200, "GET", r+"/box/ubuntu?expanded=true", nil)
	box := out["box"].(map[string]any)
	if box["state"] != "AVAILABLE" || box["downloads"] != "1" || len(box["versions"].([]any)) != 1 {
		t.Fatalf("box %v", box)
	}

	// Search sees it anonymously; filters apply.
	_, out = e.do("GET", hcpBase+"/search?q=ubu&providers=virtualbox", nil, false)
	if n := len(out["boxes"].([]any)); n != 1 {
		t.Fatalf("search: %v", out)
	}
	_, out = e.do("GET", hcpBase+"/search?providers=libvirt", nil, false)
	if n := len(out["boxes"].([]any)); n != 0 {
		t.Fatalf("search libvirt: %v", out)
	}

	// Private boxes disappear for anonymous callers.
	e.must(200, "PUT", r+"/box/ubuntu", map[string]any{"is_private": true})
	if st, _ := e.do("GET", r+"/box/ubuntu", nil, false); st != 401 {
		t.Fatalf("anonymous private box: %d", st)
	}
	e.must(200, "PUT", v+"/revoke", nil)
	e.must(200, "DELETE", r+"/box/ubuntu", nil)
	e.must(404, "GET", r+"/box/ubuntu", nil)
	e.must(200, "DELETE", r, nil)
}

// TestVagrantCloudFlow follows what `vagrant cloud publish` does through
// the vagrant_cloud gem, then what `vagrant box add` reads.
func TestVagrantCloudFlow(t *testing.T) {
	e := newEnv(t, true)
	loc := map[string]any{"organization_id": e.s.BootstrapOrg.ID, "project_id": e.s.BootstrapProject.ID}
	e.must(200, "POST", hcpBase+"/registries", map[string]any{"name": "acme", "location": loc})

	e.must(200, "GET", "/api/v2/authenticate", nil)
	e.must(404, "GET", "/api/v2/box/acme/debian", nil)
	e.must(200, "POST", "/api/v2/boxes", map[string]any{"box": map[string]any{"username": "acme", "name": "debian", "short_description": "Debian", "is_private": false}})
	e.must(200, "POST", "/api/v2/box/acme/debian/versions", map[string]any{"version": map[string]any{"version": "12.1.0", "description": "bookworm"}})
	vp := "/api/v2/box/acme/debian/version/12.1.0"
	e.must(200, "POST", vp+"/providers", map[string]any{"provider": map[string]any{"name": "libvirt", "architecture": "arm64", "default_architecture": true, "checksum": "x", "checksum_type": "sha256"}})
	e.must(200, "POST", vp+"/providers", map[string]any{"provider": map[string]any{"name": "libvirt", "architecture": "amd64", "default_architecture": false}})

	du := e.must(200, "GET", vp+"/provider/libvirt/arm64/upload/direct", nil)
	put(t, du["upload_path"].(string), []byte("arm-box"))
	cb, _ := url.Parse(du["callback"].(string))
	e.must(200, "PUT", cb.Path, nil)
	up := e.must(200, "GET", vp+"/provider/libvirt/amd64/upload", nil)
	put(t, up["upload_path"].(string), []byte("amd-box"))
	e.must(200, "PUT", vp+"/release", nil)

	// v1 provider path resolves to the default architecture.
	out := e.must(200, "GET", "/api/v1/box/acme/debian/version/12.1.0/provider/libvirt", nil)
	if out["architecture"] != "arm64" {
		t.Fatalf("v1 default arch: %v", out)
	}

	// Metadata, from both URLs vagrant tries, readable anonymously.
	for _, p := range []string{"/api/v2/vagrant/acme/debian", "/acme/debian"} {
		st, md := e.do("GET", p, nil, false)
		if st != 200 || md["name"] != "acme/debian" {
			t.Fatalf("%s: %d %v", p, st, md)
		}
		provs := md["versions"].([]any)[0].(map[string]any)["providers"].([]any)
		if len(provs) != 2 {
			t.Fatalf("providers %v", provs)
		}
		for _, pv := range provs {
			pm := pv.(map[string]any)
			want := map[string]string{"arm64": "arm-box", "amd64": "amd-box"}[pm["architecture"].(string)]
			if got := string(get(t, pm["url"].(string))); got != want {
				t.Fatalf("%s download: %q want %q", pm["architecture"], got, want)
			}
		}
	}

	// Vagrant probes metadata URLs with HEAD and checks the content type.
	req, _ := http.NewRequest("HEAD", e.srv.URL+"/api/v2/vagrant/acme/debian", nil)
	req.Header.Set("Accept", "application/json")
	resp, _ := http.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Content-Type"), "json") {
		t.Fatalf("HEAD metadata: %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}

	// Browsers asking for /acme/debian get the UI, not JSON.
	resp, _ = http.Get(e.srv.URL + "/acme/debian")
	resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("UI content type %q", ct)
	}

	// Unauthenticated writes are refused; bad tokens get 401.
	if st, _ := e.do("POST", "/api/v2/box/acme/debian/versions", map[string]any{"version": map[string]any{"version": "2"}}, false); st != 401 {
		t.Fatalf("anonymous write: %d", st)
	}
	req, _ = http.NewRequest("GET", e.srv.URL+"/api/v2/authenticate", nil)
	req.Header.Set("Authorization", "Bearer nope")
	resp, _ = http.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Fatalf("bad token: %d", resp.StatusCode)
	}

	// Removing the last architecture removes the provider.
	e.must(200, "DELETE", vp+"/provider/libvirt/amd64", nil)
	e.must(200, "DELETE", vp+"/provider/libvirt/arm64", nil)
	e.must(404, "GET", hcpBase+"/registry/acme/box/debian/version/12.1.0/provider/libvirt", nil)
}
