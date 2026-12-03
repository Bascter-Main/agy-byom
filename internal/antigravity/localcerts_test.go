package antigravity

import (
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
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
