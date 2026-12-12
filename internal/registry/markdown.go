package registry

import (
	"bytes"

	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

var (
	md     = goldmark.New(goldmark.WithExtensions(extension.GFM))
	policy = bluemonday.UGCPolicy()
)

// RenderMarkdown turns user-supplied markdown into sanitized HTML.
func RenderMarkdown(src string) string {
	if src == "" {
		return ""
	}
	var b bytes.Buffer
	if err := md.Convert([]byte(src), &b); err != nil {
		return policy.Sanitize(src)
	}
	return policy.Sanitize(b.String())
}
