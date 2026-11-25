package update

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/blake2b"
)

// A release's checksums.txt comes from the same place as its binaries, so on
// its own it only catches a corrupted download. Two things tie it to us:
//
//   - From the first release after v0.2.0, CI signs checksums.txt with the
//     project's minisign key and publishes checksums.txt.minisig. The public
//     half is release.pub, compiled in here and copied into site/install.sh.
//   - The releases before signing are pinned: legacySums holds the SHA-256 of
//     each one's checksums.txt as published.

// ReleaseKey is the project's minisign public key (the file's contents). An
// empty key means this build can only install the pinned legacy releases.
//
//go:embed release.pub
var ReleaseKey string

// legacySums pins checksums.txt for releases published before signing.
var legacySums = map[string]string{
	"v0.1.0": "5f0929f5d5440794a16c7b36f5f6c8e52dc31ccb3445cb59d13844678d4a5453",
	"v0.1.1": "812bb3c7b32e5758460eb82292f3977680577805359130570e60909c3b5a069d",
	"v0.1.2": "1228e2aa1ca371725770e33555e2fa573be76b151d2c8b7fbc958d65d01925c0",
	"v0.2.0": "b8899adcb155625311321e83c62d18aa42a052b7d7e28e68f5ec8b07b0b7f3e2",
}

// LegacySums reports the pinned checksums.txt hash for an unsigned release.
func LegacySums(version string) (string, bool) {
	h, ok := legacySums[version]
	return h, ok
}

// PublicKey is a parsed minisign public key.
type PublicKey struct {
	ID  [8]byte
	Key ed25519.PublicKey
}

// ParsePublicKey reads a minisign public key: the .pub file (an untrusted
// comment line, then the key) or the bare base64 line.
func ParsePublicKey(text string) (PublicKey, error) {
	var line string
	for _, l := range strings.Split(strings.TrimSpace(text), "\n") {
		l = strings.TrimSpace(l)
		if l != "" && !strings.HasPrefix(l, "untrusted comment:") {
			line = l
			break
		}
	}
	b, err := base64.StdEncoding.DecodeString(line)
	if err != nil || len(b) != 2+8+ed25519.PublicKeySize || string(b[:2]) != "Ed" {
		return PublicKey{}, errors.New("not a minisign public key")
	}
	var pk PublicKey
	copy(pk.ID[:], b[2:10])
	pk.Key = ed25519.PublicKey(bytes.Clone(b[10:]))
	return pk, nil
}

// Verify checks a minisign signature (the .minisig file) over msg and
// returns its trusted comment. Both the legacy ("Ed") and prehashed ("ED")
// forms are accepted; the trusted comment is always checked.
func (pk PublicKey) Verify(msg, sig []byte) (string, error) {
	lines := strings.Split(strings.TrimRight(strings.ReplaceAll(string(sig), "\r\n", "\n"), "\n"), "\n")
	if len(lines) != 4 || !strings.HasPrefix(lines[0], "untrusted comment:") || !strings.HasPrefix(lines[2], "trusted comment: ") {
		return "", errors.New("malformed signature file")
	}
	s, err := base64.StdEncoding.DecodeString(strings.TrimSpace(lines[1]))
	if err != nil || len(s) != 2+8+ed25519.SignatureSize {
		return "", errors.New("malformed signature")
	}
	if !bytes.Equal(s[2:10], pk.ID[:]) {
		return "", fmt.Errorf("signed by key %X, not the asiri release key %X", s[2:10], pk.ID[:])
	}
	signed := msg
	switch string(s[:2]) {
	case "Ed":
	case "ED":
		h := blake2b.Sum512(msg)
		signed = h[:]
	default:
		return "", errors.New("unknown signature algorithm")
	}
	if !ed25519.Verify(pk.Key, signed, s[10:]) {
		return "", errors.New("bad signature")
	}
	comment := strings.TrimPrefix(lines[2], "trusted comment: ")
	global, err := base64.StdEncoding.DecodeString(strings.TrimSpace(lines[3]))
	if err != nil || !ed25519.Verify(pk.Key, append(bytes.Clone(s[10:]), comment...), global) {
		return "", errors.New("bad signature on the trusted comment")
	}
	return comment, nil
}

// VerifySums checks a release's checksums.txt (and checksums.txt.minisig,
// nil if the release has none) against the pins and ReleaseKey.
func VerifySums(version string, sums, sig []byte) error {
	return verifySums(version, sums, sig, ReleaseKey)
}

// verifySums decides whether checksums.txt for version is ours: a pinned
// legacy release must match its pin; any other release must carry a valid
// signature whose trusted comment names that version (so an older signed
// checksums.txt can't stand in for a newer release).
func verifySums(version string, sums, sig []byte, key string) error {
	if want, ok := legacySums[version]; ok {
		h := sha256.Sum256(sums)
		if hex.EncodeToString(h[:]) != want {
			return fmt.Errorf("checksums.txt for %s doesn't match the copy pinned in asiri; not installing it", version)
		}
		return nil
	}
	if strings.TrimSpace(key) == "" {
		return fmt.Errorf("this asiri has no release key, so it can't check %s; reinstall with the install script", version)
	}
	if sig == nil {
		return fmt.Errorf("release %s isn't signed (no checksums.txt.minisig); not installing it", version)
	}
	pk, err := ParsePublicKey(key)
	if err != nil {
		return err
	}
	comment, err := pk.Verify(sums, sig)
	if err != nil {
		return fmt.Errorf("checksums.txt for %s: %w; not installing it", version, err)
	}
	for _, f := range strings.Fields(comment) {
		if f == version {
			return nil
		}
	}
	return fmt.Errorf("checksums.txt.minisig is for %q, not %s; not installing it", comment, version)
}
