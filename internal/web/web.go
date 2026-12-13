// Package web serves the single-page UI built from ../../ui into dist/.
package web

import (
	"bytes"
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"path"
	"runtime/debug"
	"strings"
)

//go:embed all:dist
var dist embed.FS

var notBuilt = []byte(`<!doctype html><title>Open Vagrant Registry</title>
<p>The UI is not built into this binary. Run <code>make ui</code> and rebuild. The APIs work regardless.</p>`)

// RUM is what the UI starts real user monitoring with. Provider names the
// SDK; the fields after it are the ones that SDK uses.
type RUM struct {
	Provider          string  `json:"provider"`
	URL               string  `json:"url"`
	ClientToken       string  `json:"clientToken,omitempty"`
	ApplicationID     string  `json:"applicationId"`
	Service           string  `json:"service"`
	Env               string  `json:"env"`
	Version           string  `json:"version"`
	SessionSampleRate float64 `json:"sessionSampleRate"`
	// OpenObserve only.
	Org              string  `json:"organizationIdentifier,omitempty"`
	ReplaySampleRate float64 `json:"sessionReplaySampleRate,omitempty"`
	Privacy          string  `json:"defaultPrivacyLevel,omitempty"`
}

// Options are the settings the server passes to the UI.
type Options struct {
	RUM *RUM `json:"rum,omitempty"`
}

// Version names this build for RUM events: the commit of a build from a
// checkout, else the module version. RUM tags allow letters, digits and
// - _ : . / only.
func Version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "dev"
	}
	var rev, dirty string
	for _, s := range info.Settings {
		switch {
		case s.Key == "vcs.revision" && len(s.Value) >= 12:
			rev = s.Value[:12]
		case s.Key == "vcs.modified" && s.Value == "true":
			dirty = "-dirty"
		}
	}
	if rev != "" {
		return rev + dirty
	}
	if v := info.Main.Version; v != "" && v != "(devel)" {
		return strings.ReplaceAll(v, "+", "-")
	}
	return "dev"
}

// withOptions puts the options into index.html as JSON the UI reads before
// it starts. json.Marshal escapes <, > and &, so the value cannot end the
// script element.
func withOptions(index []byte, o Options) []byte {
	if o.RUM == nil {
		return index
	}
	j, err := json.Marshal(o)
	if err != nil {
		panic(err)
	}
	tag := append(append([]byte(`<script id="ovr-options" type="application/json">`), j...), "</script>"...)
	if i := bytes.Index(index, []byte("</head>")); i >= 0 {
		return append(append(append([]byte{}, index[:i]...), tag...), index[i:]...)
	}
	return append(tag, index...)
}

// Handler serves static files, and index.html for any other path so the
// client-side router can handle it.
func Handler(o Options) http.Handler {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	index, err := fs.ReadFile(sub, "index.html")
	if err != nil {
		index = notBuilt
	}
	index = withOptions(index, o)
	files := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if p != "" && p != "index.html" {
			if f, err := sub.Open(p); err == nil {
				f.Close()
				if strings.HasPrefix(p, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(index)
	})
}
