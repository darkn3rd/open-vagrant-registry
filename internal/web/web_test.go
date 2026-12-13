package web

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestWithOptions(t *testing.T) {
	index := []byte("<html><head><title>x</title></head><body></body></html>")
	if got := withOptions(index, Options{}); string(got) != string(index) {
		t.Errorf("no RUM should leave index.html alone, got %s", got)
	}

	// A value that tries to end the script element stays inside it.
	got := string(withOptions(index, Options{RUM: &RUM{Provider: "faro", URL: "https://a/</script><script>alert(1)</script>"}}))
	const open = `<script id="ovr-options" type="application/json">`
	i := strings.Index(got, open)
	j := strings.Index(got, "</script></head>")
	if i < 0 || j < i {
		t.Fatalf("options not in head: %s", got)
	}
	if strings.Count(got, "</script>") != 1 {
		t.Fatalf("value ended the script element: %s", got)
	}
	var o Options
	if err := json.Unmarshal([]byte(got[i+len(open):j]), &o); err != nil {
		t.Fatal(err)
	}
	if o.RUM.URL != "https://a/</script><script>alert(1)</script>" {
		t.Errorf("URL = %q", o.RUM.URL)
	}

	// The page shown when the UI is not built has no head.
	if got := string(withOptions(notBuilt, Options{RUM: &RUM{Provider: "otel"}})); !strings.HasPrefix(got, open) {
		t.Errorf("options missing from the unbuilt page: %s", got)
	}
}
