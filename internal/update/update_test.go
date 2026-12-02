package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// release serves a fake GitHub API and release downloads. sig, when not
// nil, is served as checksums.txt.minisig.
func release(t *testing.T, tag string, bin []byte, sums string, sig []byte) Source {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"tag_name":"` + tag + `"}`))
	})
	mux.HandleFunc("/dl/"+tag+"/checksums.txt", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(sums)) })
	if sig != nil {
		mux.HandleFunc("/dl/"+tag+"/checksums.txt.minisig", func(w http.ResponseWriter, r *http.Request) { w.Write(sig) })
	}
	mux.HandleFunc("/dl/"+tag+"/"+AssetName(tag, "darwin", "arm64"), func(w http.ResponseWriter, r *http.Request) { w.Write(bin) })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return Source{API: srv.URL + "/api", Download: srv.URL + "/dl", GOOS: "darwin", GOARCH: "arm64", Key: testdata(t, "test.pub")}
}

func testdata(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func sum(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

// The testdata files were made with minisign 0.12: checksums.txt lists the
// binary below for v0.3.0 and is signed by test.pub.
var testBin = []byte("#!/bin/sh\necho new asiri\n")

func TestFetchVerifies(t *testing.T) {
	ctx := context.Background()
	sums := testdata(t, "checksums.txt")
	sig := []byte(testdata(t, "checksums.txt.minisig"))
	src := release(t, "v0.3.0", testBin, sums, sig)
	if tag, err := src.Latest(ctx); err != nil || tag != "v0.3.0" {
		t.Fatalf("latest %q %v", tag, err)
	}
	got, err := src.Fetch(ctx, "v0.3.0")
	if err != nil || string(got) != string(testBin) {
		t.Fatalf("fetch: %v", err)
	}
	// Legacy (non-prehashed) minisign signatures verify too.
	if _, err := release(t, "v0.3.0", testBin, sums, []byte(testdata(t, "legacy.minisig"))).Fetch(ctx, "v0.3.0"); err != nil {
		t.Fatalf("legacy signature: %v", err)
	}

	name := AssetName("v0.3.0", "darwin", "arm64")
	for _, c := range []struct {
		why  string
		src  Source
		want string
	}{
		{"tampered binary", release(t, "v0.3.0", []byte("evil"), sums, sig), "checksum mismatch"},
		{"checksums rewritten to match a tampered binary", release(t, "v0.3.0", []byte("evil"), sum([]byte("evil"))+"  "+name+"\n", sig), "bad signature"},
		{"unsigned release", release(t, "v0.3.0", testBin, sums, nil), "isn't signed"},
		{"signed by another key", release(t, "v0.3.0", testBin, sums, []byte(testdata(t, "other.minisig"))), "not the asiri release key"},
		{"an older release's signature", release(t, "v0.3.0", testBin, sums, []byte(testdata(t, "old.minisig"))), "not v0.3.0"},
		{"no release key in this build", func() Source { s := release(t, "v0.3.0", testBin, sums, sig); s.Key = " "; return s }(), "no release key"},
	} {
		if _, err := c.src.Fetch(ctx, "v0.3.0"); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", c.why, err, c.want)
		}
	}
	missing := release(t, "v0.3.0", testBin, sums, sig)
	missing.GOOS = "linux"
	if _, err := missing.Fetch(ctx, "v0.3.0"); err == nil || !strings.Contains(err.Error(), "no entry") {
		t.Fatalf("missing checksum: %v", err)
	}
	if _, err := src.Fetch(ctx, "v9.9.9"); err == nil || !strings.Contains(err.Error(), "doesn't exist") {
		t.Fatalf("unknown version: %v", err)
	}
	if _, err := src.Fetch(ctx, "latest; rm -rf"); err == nil {
		t.Fatal("bad tag accepted")
	}
	// The helper isn't in this checksums.txt.
	if _, err := src.FetchHelper(ctx, "v0.3.0"); !errors.Is(err, ErrNoAsset) {
		t.Fatalf("helper missing from the release: %v", err)
	}
	if HelperAssetName("v0.2.0", "arm64") != "asiri-touchid-v0.2.0-darwin-arm64" {
		t.Fatal(HelperAssetName("v0.2.0", "arm64"))
	}
}

// Releases from before signing are pinned: their checksums.txt must be the
// one published, byte for byte.
func TestFetchLegacyPinned(t *testing.T) {
	ctx := context.Background()
	name := AssetName("v0.2.0", "darwin", "arm64")
	forged := release(t, "v0.2.0", testBin, sum(testBin)+"  "+name+"\n", nil)
	if _, err := forged.Fetch(ctx, "v0.2.0"); err == nil || !strings.Contains(err.Error(), "pinned") {
		t.Fatalf("forged v0.2.0 checksums accepted: %v", err)
	}
	// Exercise the accepting path with a pin we control.
	sums := "abc  other\n" + sum(testBin) + "  ./darwin-arm64/" + name + "\n"
	h := sha256.Sum256([]byte(sums))
	saved := legacySums["v0.2.0"]
	legacySums["v0.2.0"] = hex.EncodeToString(h[:])
	t.Cleanup(func() { legacySums["v0.2.0"] = saved })
	if b, err := release(t, "v0.2.0", testBin, sums, nil).Fetch(ctx, "v0.2.0"); err != nil || string(b) != string(testBin) {
		t.Fatalf("pinned legacy release: %v", err)
	}
}

// site/install.sh carries the same key and pins as this package.
func TestInstallScriptAgrees(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "site", "install.sh"))
	if err != nil {
		t.Fatal(err)
	}
	script := string(b)
	key := ""
	for _, l := range strings.Split(strings.TrimSpace(ReleaseKey), "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "untrusted comment:") {
			key = l
		}
	}
	if !strings.Contains(script, "release_key=\""+key+"\"\n") {
		t.Errorf("site/install.sh release_key doesn't match internal/update/release.pub (%q)", key)
	}
	for v, h := range legacySums {
		if !strings.Contains(script, v+") known="+h+" ;;") {
			t.Errorf("site/install.sh doesn't pin %s as %s", v, h)
		}
	}
}

func TestReplace(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "asiri")
	os.WriteFile(target, []byte("old"), 0o755)
	if err := Replace(target, []byte("new")); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(target)
	fi, _ := os.Stat(target)
	if string(b) != "new" || fi.Mode().Perm()&0o100 == 0 {
		t.Fatalf("content %q mode %v", b, fi.Mode())
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".asiri-update-*")); len(left) != 0 {
		t.Fatalf("temp files left: %v", left)
	}
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"v0.2.0", "v0.1.0", true}, {"v0.1.0", "v0.1.0", false}, {"v0.1.0", "v0.2.0", false},
		{"v0.10.0", "v0.9.9", true}, {"v1.0.0", "dev", true}, {"dev", "v0.1.0", false},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%s, %s) = %v", c.a, c.b, got)
		}
	}
}
