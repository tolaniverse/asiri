package main

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// The homepage, the install script and the Compose file must name the same
// release, and that release must be pinned in the script. `go run ./dev pin`
// keeps them together; this catches hand edits that don't.
func TestPinnedVersionsAgree(t *testing.T) {
	read := func(p string) string {
		b, err := os.ReadFile(filepath.Join("..", p))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	install, compose, home := read("site/install.sh"), read("deploy/compose.yaml"), read("site/index.html")

	m := pinnedVersionRE.FindStringSubmatch(install)
	if m == nil {
		t.Fatal("site/install.sh has no pinned_version")
	}
	v := m[1]
	if !regexp.MustCompile(`(?m)^    ` + regexp.QuoteMeta(v) + `\) known=[0-9a-f]{64} ;;$`).MatchString(install) {
		t.Errorf("site/install.sh pins %s but has no known checksums for it", v)
	}
	c := composeImageRE.FindStringSubmatch(compose)
	if c == nil || !regexp.MustCompile(`^`+regexp.QuoteMeta(v)+`@sha256:[0-9a-f]{64}$`).MatchString(c[1]) {
		t.Errorf("deploy/compose.yaml defaults to %q, want %s@sha256:<digest>", c, v)
	}
	versions := homeVersionRE.FindAllString(home, -1)
	if len(versions) == 0 {
		t.Error("site/index.html names no data-release version")
	}
	for _, got := range versions {
		if got != "data-release>"+v+"<" {
			t.Errorf("site/index.html says %s, install.sh pins %s", got, v)
		}
	}
	// No other bare release number on the homepage to drift.
	stripped := homeVersionRE.ReplaceAllString(home, "")
	if loose := regexp.MustCompile(`v\d+\.\d+\.\d+`).FindAllString(stripped, -1); len(loose) > 0 {
		t.Errorf("site/index.html mentions %v outside data-release spans", loose)
	}
}
