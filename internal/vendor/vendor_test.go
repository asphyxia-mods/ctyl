package vendor

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/armor"

	"ctyl/internal/policy"
)

// fixture writes a key file and returns a distribution trusting it.
func fixture(t *testing.T) (root string, d policy.Distribution, signer *openpgp.Entity) {
	t.Helper()
	root = t.TempDir()
	e, err := openpgp.NewEntity("Test Vendor", "", "vendor@example.invalid", nil)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	w, _ := armor.Encode(&buf, openpgp.PublicKeyType, nil)
	if err := e.Serialize(w); err != nil {
		t.Fatal(err)
	}
	w.Close()
	if err := os.WriteFile(filepath.Join(root, "vendor.asc"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return root, policy.Distribution{Name: "test", SigningKey: "vendor.asc", SigningFingerprint: fmt.Sprintf("%X", e.PrimaryKey.Fingerprint)}, e
}

func sign(t *testing.T, e *openpgp.Entity, data []byte) []byte {
	t.Helper()
	var sig bytes.Buffer
	if err := openpgp.ArmoredDetachSign(&sig, e, bytes.NewReader(data), nil); err != nil {
		t.Fatal(err)
	}
	return sig.Bytes()
}

func TestSignatureVerification(t *testing.T) {
	root, d, signer := fixture(t)
	archive := filepath.Join(root, "jdk.tar.gz")
	data := []byte("pretend this is a JDK")
	os.WriteFile(archive, data, 0o644)

	got, err := SignatureCheck(root, d, archive, sign(t, signer, data))
	if err != nil || !strings.EqualFold(got, d.SigningFingerprint) {
		t.Fatalf("valid signature rejected: %v %s", err, got)
	}

	os.WriteFile(archive, append(data, '!'), 0o644)
	if _, err := SignatureCheck(root, d, archive, sign(t, signer, data)); err == nil {
		t.Error("tampered archive accepted")
	}

	other, _ := openpgp.NewEntity("Mirror", "", "mirror@example.invalid", nil)
	os.WriteFile(archive, data, 0o644)
	if _, err := SignatureCheck(root, d, archive, sign(t, other, data)); err == nil {
		t.Error("archive signed by an untrusted key accepted")
	}

	wrongPin := d
	wrongPin.SigningFingerprint = strings.Repeat("A", 40)
	if _, err := SignatureCheck(root, wrongPin, archive, sign(t, signer, data)); err == nil {
		t.Error("key file without the pinned fingerprint accepted")
	}
}

func TestPinnedVendorKeysMatchPolicy(t *testing.T) {
	p, err := policy.Load("../../policy")
	if err != nil {
		t.Fatal(err)
	}
	for name, d := range p.Distributions {
		if d.SigningKey == "" {
			continue
		}
		if _, err := (&Fetcher{RootDir: "../.."}).keyring(d); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestLatestVersionRevalidatesWithETag(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"v1"`)
		fmt.Fprint(w, `[{"tag_name": "21.0.14.7.1"}]`)
	}))
	defer srv.Close()
	d := policy.Distribution{Name: "corretto", Kind: "corretto", ReleasesAPI: srv.URL + "/releases"}
	l := policy.Line{Major: 21}

	f := &Fetcher{Client: srv.Client()}
	if v, err := f.LatestVersion(d, l); err != nil || v != "21.0.14.7.1" || f.ETag != `"v1"` {
		t.Fatalf("got %q, etag %q, err %v", v, f.ETag, err)
	}
	f = &Fetcher{Client: srv.Client(), IfNoneMatch: `"v1"`}
	if _, err := f.LatestVersion(d, l); !errors.Is(err, ErrNotModified) {
		t.Fatalf("want ErrNotModified, got %v", err)
	}
}

func TestCorrettoLatestVersionSelectsHighestVersion(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[{"tag_name":"17.0.20.8.1"},{"tag_name":"17.0.21.1.2"},{"tag_name":"17.0.21.0.11"}]`)
	}))
	defer srv.Close()
	d := policy.Distribution{Name: "corretto", Kind: "corretto", ReleasesAPI: srv.URL + "/releases"}
	f := &Fetcher{Client: srv.Client()}
	got, err := f.LatestVersion(d, policy.Line{Major: 17})
	if err != nil || got != "17.0.21.1.2" {
		t.Fatalf("LatestVersion = %q, %v", got, err)
	}
}

func TestValidateArchAndJava8RuntimeVersion(t *testing.T) {
	for _, ok := range [][2]string{{"x86_64", "x86_64"}, {"x86_64", "amd64"}, {"aarch64", "aarch64"}} {
		if err := validateArch(ok[0], ok[1]); err != nil {
			t.Errorf("validateArch(%q, %q) = %v", ok[0], ok[1], err)
		}
	}
	for _, bad := range [][2]string{{"x86_64", "aarch64"}, {"aarch64", "amd64"}, {"riscv64", "riscv64"}} {
		if err := validateArch(bad[0], bad[1]); err == nil {
			t.Errorf("validateArch(%q, %q) accepted", bad[0], bad[1])
		}
	}
	if got := releaseRuntimeVersion(map[string]string{"JAVA_VERSION": "1.8.0_514"}); got != "1.8.0_514" {
		t.Errorf("releaseRuntimeVersion = %q", got)
	}
	if got := releaseRuntimeVersion(map[string]string{"JAVA_RUNTIME_VERSION": "17.0.21+9", "JAVA_VERSION": "17.0.21"}); got != "17.0.21+9" {
		t.Errorf("releaseRuntimeVersion = %q", got)
	}
}

func TestFetcherRejectsHTTPDowngradeRedirect(t *testing.T) {
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "plain")
	}))
	defer plain.Close()
	tlsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plain.URL+"/downgrade", http.StatusFound)
	}))
	defer tlsSrv.Close()
	f := &Fetcher{Client: tlsSrv.Client()}
	if _, err := f.get(tlsSrv.URL + "/start"); err == nil || !strings.Contains(err.Error(), "non-https") {
		t.Fatalf("expected non-https redirect rejection, got %v", err)
	}
}
