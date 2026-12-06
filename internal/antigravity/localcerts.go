package antigravity

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

// LocalCertPaths holds the generated loopback TLS material and combined CA bundle.
type LocalCertPaths struct {
	Dir        string
	CACert     string
	CAKey      string
	ServerCert string
	ServerKey  string
	BundlePath string // System CA bundle + local CA (empty if no system CA bundle file found)
}

var systemCABundleCandidates = []string{
	"/etc/ssl/certs/ca-certificates.crt",                // Debian/Ubuntu/Gentoo/Arch
	"/etc/pki/tls/certs/ca-bundle.crt",                  // Fedora/RHEL 6+
	"/etc/ssl/ca-bundle.pem",                            // openSUSE
	"/etc/pki/ca-trust/extracted/pem/tls-ca-bundle.pem", // CentOS/RHEL 7+
	"/etc/ssl/cert.pem",                                 // macOS / Alpine / BSD
}

// DefaultCertsDir returns ~/.config/agy-byom/certs (or the platform config dir).
func DefaultCertsDir(configDir string) string {
	return filepath.Join(configDir, "certs")
}

// EnsureLocalCerts creates (or reuses) a local ECDSA Root CA, a 127.0.0.1/localhost
// server leaf certificate, and a combined system+local CA bundle so Antigravity's
// gRPC clients (voice-rap) trust local TLS termination without disabling system CAs.
func EnsureLocalCerts(dir string) (LocalCertPaths, error) {
	paths := LocalCertPaths{
		Dir:        dir,
		CACert:     filepath.Join(dir, "ca.crt"),
		CAKey:      filepath.Join(dir, "ca.key"),
		ServerCert: filepath.Join(dir, "server.crt"),
		ServerKey:  filepath.Join(dir, "server.key"),
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return LocalCertPaths{}, fmt.Errorf("create certs dir: %w", err)
	}

	caCert, caKey, caPEM, err := loadOrCreateCA(paths.CACert, paths.CAKey)
	if err != nil {
		return LocalCertPaths{}, err
	}
	if err := ensureLeafCert(paths.ServerCert, paths.ServerKey, caCert, caKey); err != nil {
		return LocalCertPaths{}, err
	}

	bundleCandidate := filepath.Join(dir, "ca-bundle.pem")
	if sysPEM := readSystemCABundle(bundleCandidate); len(sysPEM) > 0 {
		var buf bytes.Buffer
		buf.Write(sysPEM)
		if sysPEM[len(sysPEM)-1] != '\n' {
			buf.WriteByte('\n')
		}
		buf.Write(caPEM)
		if err := writeFileIfChanged(bundleCandidate, buf.Bytes(), 0o644); err != nil {
			return LocalCertPaths{}, fmt.Errorf("write ca-bundle.pem: %w", err)
		}
		paths.BundlePath = bundleCandidate
	}
	return paths, nil
}

func loadOrCreateCA(certPath, keyPath string) (*x509.Certificate, *ecdsa.PrivateKey, []byte, error) {
	if cert, key, certPEM, err := loadValidCA(certPath, keyPath); err == nil {
		return cert, key, certPEM, nil
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("generate CA key: %w", err)
	}
	serial, err := randomSerial()
	if err != nil {
		return nil, nil, nil, err
	}
	now := time.Now().Add(-5 * time.Minute)
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   "agy-byom Local CA",
			Organization: []string{"agy-byom"},
		},
		NotBefore:             now,
		NotAfter:              now.Add(10 * 365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLenZero:        true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("create CA cert: %w", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, nil, nil, err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, nil, nil, err
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	if err := writeFileIfChanged(keyPath, keyPEM, 0o600); err != nil {
		return nil, nil, nil, err
	}
	if err := writeFileIfChanged(certPath, certPEM, 0o644); err != nil {
		return nil, nil, nil, err
	}
	return cert, key, certPEM, nil
}

func loadValidCA(certPath, keyPath string) (*x509.Certificate, *ecdsa.PrivateKey, []byte, error) {
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return nil, nil, nil, err
	}
	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, nil, nil, err
	}
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, nil, nil, err
	}
	ecKey, ok := pair.PrivateKey.(*ecdsa.PrivateKey)
	if !ok {
		return nil, nil, nil, errors.New("unexpected CA key type")
	}
	cert, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return nil, nil, nil, err
	}
	if !cert.IsCA || time.Now().Add(30*24*time.Hour).After(cert.NotAfter) {
		return nil, nil, nil, errors.New("CA expired or invalid")
	}
	return cert, ecKey, certPEM, nil
}

func ensureLeafCert(certPath, keyPath string, caCert *x509.Certificate, caKey *ecdsa.PrivateKey) error {
	if leafValid(certPath, keyPath, caCert) {
		return nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return fmt.Errorf("generate server key: %w", err)
	}
	serial, err := randomSerial()
	if err != nil {
		return err
	}
	now := time.Now().Add(-5 * time.Minute)
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   "127.0.0.1",
			Organization: []string{"agy-byom"},
		},
		NotBefore:   now,
		NotAfter:    now.Add(825 * 24 * time.Hour),
		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
		DNSNames:    []string{"localhost"},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, caCert, &key.PublicKey, caKey)
	if err != nil {
		return fmt.Errorf("sign server cert: %w", err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	if err := writeFileIfChanged(keyPath, keyPEM, 0o600); err != nil {
		return err
	}
	return writeFileIfChanged(certPath, certPEM, 0o644)
}

func leafValid(certPath, keyPath string, caCert *x509.Certificate) bool {
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return false
	}
	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		return false
	}
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil || len(pair.Certificate) == 0 {
		return false
	}
	cert, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil || time.Now().Add(30*24*time.Hour).After(cert.NotAfter) {
		return false
	}
	roots := x509.NewCertPool()
	roots.AddCert(caCert)
	_, err = cert.Verify(x509.VerifyOptions{
		Roots:     roots,
		DNSName:   "127.0.0.1",
		KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	})
	return err == nil
}

func readSystemCABundle(excludePath string) []byte {
	var candidates []string
	if envPath := os.Getenv("SSL_CERT_FILE"); envPath != "" && envPath != excludePath {
		candidates = append(candidates, envPath)
	}
	candidates = append(candidates, systemCABundleCandidates...)
	for _, p := range candidates {
		if p == "" || p == excludePath {
			continue
		}
		if raw, err := os.ReadFile(p); err == nil && len(raw) > 0 {
			return raw
		}
	}
	return nil
}

func randomSerial() (*big.Int, error) {
	limit := new(big.Int).Lsh(big.NewInt(1), 128)
	return rand.Int(rand.Reader, limit)
}

func writeFileIfChanged(path string, data []byte, mode os.FileMode) error {
	if existing, err := os.ReadFile(path); err == nil && bytes.Equal(existing, data) {
		return nil
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".cert-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if runtime.GOOS != "windows" {
		_ = tmp.Chmod(mode)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return replaceFile(tmpName, path)
}

// TrustStoreStatus is a read-only diagnostic of the macOS trust-store split:
// SSL_CERT_FILE consumers trust only the PEM bundle, while Security.framework
// clients (Safari, Chromium) trust the Keychain and ignore SSL_CERT_FILE
// entirely. Roots that exist only in the Keychain (corporate/custom CAs, some
// Apple-managed roots) are invisible to bundle consumers.
type TrustStoreStatus struct {
	Checked         bool     `json:"checked"`
	Available       bool     `json:"available"`
	BundlePath      string   `json:"bundlePath,omitempty"`
	BundleCerts     int      `json:"bundleCerts"`
	KeychainCerts   int      `json:"keychainCerts"`
	MissingCerts    int      `json:"missingCerts"`
	MissingSubjects int      `json:"missingSubjects"`
	MissingSample   []string `json:"missingSample,omitempty"`
	Note            string   `json:"note,omitempty"`
}

// runTrustStoreCmd is a test seam for the read-only `security` invocation.
var runTrustStoreCmd = func(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).Output()
}

// InspectTrustStoreGap reports macOS Keychain CA certificates that are missing
// from bundlePath (the SSL_CERT_FILE bundle). It only reads: `security
// find-certificate -a -p` exports PEM without touching trust settings, and the
// bundle is parsed, never written. On non-macOS systems, when the bundle is
// absent, or when `security` is unavailable it returns Checked=false (or
// Available=false) with a Note instead of failing.
func InspectTrustStoreGap(bundlePath string) TrustStoreStatus {
	st := TrustStoreStatus{BundlePath: bundlePath}
	if runtime.GOOS != "darwin" {
		st.Note = "Keychain trust-store comparison only applies to macOS"
		return st
	}
	st.Checked = true
	if bundlePath == "" {
		st.Note = "no SSL_CERT_FILE bundle generated (no system CA bundle found)"
		return st
	}
	bundleRaw, err := os.ReadFile(bundlePath)
	if err != nil {
		st.Note = "cannot read CA bundle: " + err.Error()
		return st
	}
	bundleDERs := parsePEMCertificates(bundleRaw)
	st.BundleCerts = len(bundleDERs)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var kcRaw []byte
	for _, kc := range []string{
		"/System/Library/Keychains/SystemRootCertificates.keychain",
		"/Library/Keychains/System.keychain",
	} {
		out, err := runTrustStoreCmd(ctx, "security", "find-certificate", "-a", "-p", kc)
		if err != nil {
			continue
		}
		kcRaw = append(kcRaw, out...)
	}
	kcDERs := parsePEMCertificates(kcRaw)
	if len(kcDERs) == 0 {
		st.Note = "security find-certificate returned no certificates (unavailable or restricted)"
		return st
	}
	st.Available = true
	st.KeychainCerts = len(kcDERs)
	inBundle := make(map[string]bool, len(bundleDERs))
	bundleSubjects := make(map[string]bool, len(bundleDERs))
	for _, der := range bundleDERs {
		inBundle[string(der)] = true
		if cert, err := x509.ParseCertificate(der); err == nil {
			bundleSubjects[cert.Subject.String()] = true
		}
	}
	seen := make(map[string]bool, len(kcDERs))
	var missingSubjects []string
	for _, der := range kcDERs {
		if inBundle[string(der)] || seen[string(der)] {
			continue
		}
		seen[string(der)] = true
		st.MissingCerts++
		cert, err := x509.ParseCertificate(der)
		// Only CA certificates matter for chain building; leaf identities in
		// the System keychain are expected to be absent from any CA bundle.
		if err != nil || !cert.IsCA || bundleSubjects[cert.Subject.String()] {
			continue
		}
		st.MissingSubjects++
		if len(missingSubjects) < 10 {
			missingSubjects = append(missingSubjects, cert.Subject.String())
		}
	}
	st.MissingSample = missingSubjects
	if st.MissingSubjects > 0 {
		st.Note = "Keychain-only CA certificates are not trusted by SSL_CERT_FILE consumers; corporate/custom CAs added to Keychain must also be added to the PEM bundle"
	}
	return st
}

// parsePEMCertificates extracts every CERTIFICATE block's DER bytes from raw.
func parsePEMCertificates(raw []byte) [][]byte {
	var ders [][]byte
	for {
		block, rest := pem.Decode(raw)
		if block == nil {
			return ders
		}
		if block.Type == "CERTIFICATE" {
			ders = append(ders, block.Bytes)
		}
		raw = rest
	}
}
