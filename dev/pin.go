package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/gingered-cat/asiri/internal/update"
)

// pin points the install script, the homepage and the Compose file at one
// release, after checking that release's signature. Run it after a release
// is published, then commit and let the site deploy.
//
//	go run ./dev pin v0.3.0
//	go run ./dev pin -image sha256:... v0.2.0   # releases without an image.txt

const releaseDownload = "https://github.com/gingered-cat/asiri/releases/download/"

var (
	pinnedVersionRE = regexp.MustCompile(`(?m)^pinned_version="(v[0-9.]+)"$`)
	knownDefaultRE  = regexp.MustCompile(`(?m)^    \*\) known= ;;$`)
	composeImageRE  = regexp.MustCompile(`\$\{ASIRI_VERSION:-([^}]*)\}`)
	homeVersionRE   = regexp.MustCompile(`data-release>v[0-9.]+<`)
	imageRefRE      = regexp.MustCompile(`^ghcr\.io/gingered-cat/asiri:(v[0-9.]+)@(sha256:[0-9a-f]{64})$`)
	digestRE        = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

func pinTask(args []string) error {
	fs := flag.NewFlagSet("pin", flag.ContinueOnError)
	digest := fs.String("image", "", "image digest (sha256:...) for releases that don't publish asiri-VERSION-image.txt")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 || !update.IsRelease(fs.Arg(0)) {
		return errors.New("usage: go run ./dev pin [-image sha256:...] vX.Y.Z")
	}
	version := fs.Arg(0)
	base := releaseDownload + version + "/"

	sums, err := download(base + "checksums.txt")
	if err != nil {
		return err
	}
	sig, err := download(base + "checksums.txt.minisig")
	if errors.Is(err, errNotFound) {
		sig = nil
	} else if err != nil {
		return err
	}
	if err := update.VerifySums(version, sums, sig); err != nil {
		return err
	}
	h := sha256.Sum256(sums)
	sumsHash := hex.EncodeToString(h[:])

	if *digest == "" {
		ref, err := verifiedAsset(base, sums, "asiri-"+version+"-image.txt")
		if err != nil {
			return fmt.Errorf("%w (pass -image sha256:... for releases without an image.txt)", err)
		}
		m := imageRefRE.FindStringSubmatch(strings.TrimSpace(string(ref)))
		if m == nil || m[1] != version {
			return fmt.Errorf("asiri-%s-image.txt: unexpected contents %q", version, ref)
		}
		*digest = m[2]
	}
	if !digestRE.MatchString(*digest) {
		return fmt.Errorf("image digest %q: want sha256:<64 hex>", *digest)
	}

	if err := rewrite("site/install.sh", func(s string) (string, error) {
		if !pinnedVersionRE.MatchString(s) || !knownDefaultRE.MatchString(s) {
			return "", errors.New("pin markers not found")
		}
		s = pinnedVersionRE.ReplaceAllString(s, `pinned_version="`+version+`"`)
		line := "    " + version + ") known=" + sumsHash + " ;;"
		if old := regexp.MustCompile(`(?m)^    ` + regexp.QuoteMeta(version) + `\) known=.*$`); old.MatchString(s) {
			return old.ReplaceAllLiteralString(s, line), nil
		}
		return knownDefaultRE.ReplaceAllLiteralString(s, line+"\n    *) known= ;;"), nil
	}); err != nil {
		return err
	}
	if err := rewrite("deploy/compose.yaml", func(s string) (string, error) {
		if !composeImageRE.MatchString(s) {
			return "", errors.New("no ${ASIRI_VERSION:-...} image default")
		}
		return composeImageRE.ReplaceAllLiteralString(s, "${ASIRI_VERSION:-"+version+"@"+*digest+"}"), nil
	}); err != nil {
		return err
	}
	if err := rewrite("site/index.html", func(s string) (string, error) {
		if !homeVersionRE.MatchString(s) {
			return "", errors.New("no data-release version")
		}
		return homeVersionRE.ReplaceAllLiteralString(s, "data-release>"+version+"<"), nil
	}); err != nil {
		return err
	}
	fmt.Printf("pinned %s\n  checksums.txt sha256 %s\n  image %s\ncommit site/install.sh, site/index.html and deploy/compose.yaml; the site deploys from main\n", version, sumsHash, *digest)
	return nil
}

var errNotFound = errors.New("not found")

func download(url string) ([]byte, error) {
	c := &http.Client{Timeout: time.Minute}
	resp, err := c.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("%s: %w", url, errNotFound)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 1<<20))
}

// verifiedAsset downloads a small release file and checks it against sums.
func verifiedAsset(base string, sums []byte, name string) ([]byte, error) {
	var want string
	for _, l := range strings.Split(string(sums), "\n") {
		if f := strings.Fields(l); len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			want = f[0]
		}
	}
	if want == "" {
		return nil, fmt.Errorf("checksums.txt has no %s", name)
	}
	b, err := download(base + name)
	if err != nil {
		return nil, err
	}
	h := sha256.Sum256(b)
	if hex.EncodeToString(h[:]) != want {
		return nil, fmt.Errorf("%s: checksum mismatch", name)
	}
	return b, nil
}

func rewrite(path string, f func(string) (string, error)) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	s, err := f(string(b))
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return os.WriteFile(path, []byte(s), 0o644)
}
