package antigravity

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestEnsureLocalCertsCreatesValidChainAndBundle(t *testing.T) {
	dir := t.TempDir()
	// Provide a fake system CA bundle via SSL_CERT_FILE so the test works on all OSes.
	fakeSysCA := filepath.Join(dir, "sys-ca.pem")
	if err := os.WriteFile(fakeSysCA, []byte("# sys-ca-marker\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SSL_CERT_FILE", fakeSysCA)

	certsDir := filepath.Join(dir, "certs")
	paths, err := EnsureLocalCerts(certsDir)
	if err != nil {
		t.Fatalf("EnsureLocalCerts: %v", err)
	}
	if paths.BundlePath == "" {
		t.Fatalf("expected non-empty BundlePath")
	}

	caRaw, err := os.ReadFile(paths.CACert)
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(caRaw)
	if block == nil {
		t.Fatalf("invalid CA PEM")
	}
	caCert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}

	leafRaw, err := os.ReadFile(paths.ServerCert)
	if err != nil {
		t.Fatal(err)
	}
	leafBlock, _ := pem.Decode(leafRaw)
	if leafBlock == nil {
		t.Fatalf("invalid leaf PEM")
	}
	leafCert, err := x509.ParseCertificate(leafBlock.Bytes)
	if err != nil {
		t.Fatal(err)
	}

	roots := x509.NewCertPool()
	roots.AddCert(caCert)
	for _, host := range []string{"127.0.0.1", "localhost"} {
		if _, err := leafCert.Verify(x509.VerifyOptions{
			Roots:     roots,
			DNSName:   host,
			KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		}); err != nil {
			t.Fatalf("verify leaf for %s: %v", host, err)
		}
	}

	if runtime.GOOS != "windows" {
		for _, k := range []string{paths.CAKey, paths.ServerKey} {
			info, err := os.Stat(k)
			if err != nil || info.Mode().Perm() != 0o600 {
				t.Fatalf("expected 0600 on %s, got %v (err=%v)", k, info.Mode().Perm(), err)
			}
		}
	}

	bundleRaw, err := os.ReadFile(paths.BundlePath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(bundleRaw), "# sys-ca-marker") || !strings.Contains(string(bundleRaw), string(caRaw)) {
		t.Fatalf("ca-bundle.pem missing system CA or local CA")
	}

	// Second call must be idempotent (reuse existing certs).
	paths2, err := EnsureLocalCerts(certsDir)
	if err != nil {
		t.Fatalf("second EnsureLocalCerts: %v", err)
	}
	leafRaw2, _ := os.ReadFile(paths2.ServerCert)
	if string(leafRaw2) != string(leafRaw) {
		t.Fatalf("expected EnsureLocalCerts to reuse existing valid leaf cert")
	}
}

func TestInstallDesktopHookExportsAndScrubsSSLCertFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX env.sh test")
	}
	_, cfg := isolateSyncEnv(t)
	t.Setenv("ZDOTDIR", "")
	sysCA := filepath.Join(t.TempDir(), "sys.pem")
	if err := os.WriteFile(sysCA, []byte("# sys\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SSL_CERT_FILE", sysCA)

	st, err := InstallDesktopHook(cfg)
	if err != nil {
		t.Fatalf("InstallDesktopHook: %v", err)
	}
	raw, err := os.ReadFile(st.EnvFile)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, `export SSL_CERT_FILE=`) || !strings.Contains(text, `AGY_BYOM_ORIG_SSL_CERT_FILE`) {
		t.Fatalf("expected env.sh to manage SSL_CERT_FILE cleanly, got:\n%s", text)
	}
}

// trustStoreTestCA builds a self-signed CA certificate usable both as a
// Keychain export fixture and as a PEM bundle fixture.
func trustStoreTestCA(t *testing.T, cn string) (*x509.Certificate, []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: cn},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return cert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

func TestInspectTrustStoreGapReportsKeychainOnlyCAs(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("Keychain comparison is macOS-only")
	}
	_, sharedPEM := trustStoreTestCA(t, "shared-root")
	_, kcOnlyPEM := trustStoreTestCA(t, "keychain-only-corp-root")
	bundle := filepath.Join(t.TempDir(), "ca-bundle.pem")
	if err := os.WriteFile(bundle, sharedPEM, 0o644); err != nil {
		t.Fatal(err)
	}
	orig := runTrustStoreCmd
	t.Cleanup(func() { runTrustStoreCmd = orig })
	runTrustStoreCmd = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		if name != "security" || len(args) == 0 || args[0] != "find-certificate" {
			t.Fatalf("unexpected command %s %v", name, args)
		}
		// Both keychains return the same export: dedup must count certs once.
		return append(append([]byte{}, sharedPEM...), kcOnlyPEM...), nil
	}
	st := InspectTrustStoreGap(bundle)
	if !st.Checked || !st.Available {
		t.Fatalf("expected checked+available, got %+v", st)
	}
	if st.BundleCerts != 1 || st.KeychainCerts != 2 {
		t.Fatalf("cert counts: bundle=%d keychain=%d", st.BundleCerts, st.KeychainCerts)
	}
	if st.MissingCerts != 1 || st.MissingSubjects != 1 {
		t.Fatalf("missing counts: certs=%d subjects=%d", st.MissingCerts, st.MissingSubjects)
	}
	if len(st.MissingSample) != 1 || !strings.Contains(st.MissingSample[0], "keychain-only-corp-root") {
		t.Fatalf("missing sample: %v", st.MissingSample)
	}
	if st.Note == "" {
		t.Fatalf("expected warning note")
	}
}

func TestInspectTrustStoreGapIgnoresNonCAAndDuplicateSubjects(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("Keychain comparison is macOS-only")
	}
	cert, certPEM := trustStoreTestCA(t, "same-subject-root")
	// A re-issued encoding of the same CA (different serial, same subject) must
	// not be reported as a missing subject; a non-CA leaf must not count either.
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	reissued := *cert
	reissued.SerialNumber = big.NewInt(2)
	reDER, err := x509.CreateCertificate(rand.Reader, &reissued, cert, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leafTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(3),
		Subject:      pkix.Name{CommonName: "system-identity-leaf"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leafTmpl, cert, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Join(t.TempDir(), "ca-bundle.pem")
	if err := os.WriteFile(bundle, certPEM, 0o644); err != nil {
		t.Fatal(err)
	}
	orig := runTrustStoreCmd
	t.Cleanup(func() { runTrustStoreCmd = orig })
	runTrustStoreCmd = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		out := append([]byte{}, certPEM...)
		out = append(out, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: reDER})...)
		out = append(out, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leafDER})...)
		return out, nil
	}
	st := InspectTrustStoreGap(bundle)
	if st.MissingCerts != 2 {
		t.Fatalf("expected 2 missing DERs (reissue + leaf), got %d", st.MissingCerts)
	}
	if st.MissingSubjects != 0 || len(st.MissingSample) != 0 || st.Note != "" {
		t.Fatalf("expected no missing subjects/warning, got %+v", st)
	}
}

func TestInspectTrustStoreGapDegradesGracefully(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("Keychain comparison is macOS-only")
	}
	orig := runTrustStoreCmd
	t.Cleanup(func() { runTrustStoreCmd = orig })
	runTrustStoreCmd = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		return nil, errors.New("security unavailable")
	}
	bundle := filepath.Join(t.TempDir(), "ca-bundle.pem")
	if err := os.WriteFile(bundle, []byte("not-pem"), 0o644); err != nil {
		t.Fatal(err)
	}
	st := InspectTrustStoreGap(bundle)
	if !st.Checked || st.Available || st.Note == "" {
		t.Fatalf("expected checked, unavailable, noted; got %+v", st)
	}
	st = InspectTrustStoreGap(filepath.Join(t.TempDir(), "missing.pem"))
	if st.Available || st.Note == "" {
		t.Fatalf("expected graceful missing-bundle note, got %+v", st)
	}
	st = InspectTrustStoreGap("")
	if st.Available || st.Note == "" {
		t.Fatalf("expected graceful empty-bundle note, got %+v", st)
	}
}

func TestParsePEMCertificatesSkipsNonCertBlocks(t *testing.T) {
	_, certPEM := trustStoreTestCA(t, "parse-root")
	raw := append([]byte("# comment\n-----BEGIN EC PRIVATE KEY-----\nZm9v\n-----END EC PRIVATE KEY-----\n"), certPEM...)
	ders := parsePEMCertificates(raw)
	if len(ders) != 1 {
		t.Fatalf("expected 1 DER, got %d", len(ders))
	}
	if len(parsePEMCertificates(nil)) != 0 {
		t.Fatalf("expected 0 DERs for nil input")
	}
}
