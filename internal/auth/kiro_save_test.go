package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// M2: saveKiro must return write failures instead of dropping them; the
// refreshed in-memory credential stays usable either way.
func TestSaveKiroReturnsWriteFailure(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("read-only dir does not block root")
	}
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T) (kiroCred, func())
	}{
		{
			name: "ide_file_read_only_dir",
			setup: func(t *testing.T) (kiroCred, func()) {
				dir := t.TempDir()
				path := filepath.Join(dir, "kiro-auth-token.json")
				if err := os.WriteFile(path, []byte(`{"accessToken":"old","refreshToken":"old-rt","expiresAt":"2020-01-01T00:00:00Z"}`), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(dir, 0o500); err != nil {
					t.Fatal(err)
				}
				return kiroCred{method: "social", idePath: path}, func() { _ = os.Chmod(dir, 0o700) }
			},
		},
		{
			name: "cli_exec_fails",
			setup: func(t *testing.T) (kiroCred, func()) {
				oldQuery, oldExec := kiroSQLiteQuery, kiroSQLiteExec
				kiroSQLiteQuery = func(context.Context, string, string) ([][2]string, error) {
					return [][2]string{{"key", `{"access_token":"old"}`}}, nil
				}
				kiroSQLiteExec = func(context.Context, string, string) error {
					return errors.New("database is locked")
				}
				return kiroCred{method: "social", dbKey: "kiro-auth"}, func() {
					kiroSQLiteQuery, kiroSQLiteExec = oldQuery, oldExec
				}
			},
		},
		{
			name: "cli_query_fails",
			setup: func(t *testing.T) (kiroCred, func()) {
				oldQuery := kiroSQLiteQuery
				kiroSQLiteQuery = func(context.Context, string, string) ([][2]string, error) {
					return nil, errors.New("sqlite3 is not installed")
				}
				return kiroCred{method: "social", dbKey: "kiro-auth"}, func() { kiroSQLiteQuery = oldQuery }
			},
		},
		{
			name: "cli_row_gone",
			setup: func(t *testing.T) (kiroCred, func()) {
				oldQuery := kiroSQLiteQuery
				kiroSQLiteQuery = func(context.Context, string, string) ([][2]string, error) {
					return nil, nil
				}
				return kiroCred{method: "social", dbKey: "kiro-auth"}, func() { kiroSQLiteQuery = oldQuery }
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, restore := tc.setup(t)
			defer restore()
			c.access, c.refresh = "new-access", "new-refresh"
			c.expires = time.Now().Add(time.Hour)

			err := saveKiro(context.Background(), c)
			if err == nil {
				t.Fatal("write failure was swallowed")
			}
			// The error must not carry token values.
			for _, secret := range []string{c.access, c.refresh} {
				if strings.Contains(err.Error(), secret) {
					t.Fatalf("error leaks a token value: %v", err)
				}
			}
		})
	}
}

// M2: KiroAuthFor serves the refreshed token even when persisting failed, and
// surfaces the failure via SaveError instead of failing the request.
func TestKiroAuthForServesTokenWhenSaveFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("read-only dir does not block root")
	}
	dir := t.TempDir()
	savedPath := filepath.Join(dir, "kiro-auth-token.json")
	raw, _ := json.Marshal(kiroSaved{
		AccessToken: "old-access", RefreshToken: "old-refresh",
		ExpiresAt:  time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano),
		AuthMethod: "social", Provider: "Google", Region: "us-east-1",
		ProfileArn: "arn:aws:codewhisperer:us-east-1:1:profile/ABC",
	})
	if err := os.WriteFile(savedPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"accessToken":"new-access","refreshToken":"new-refresh","expiresIn":3600}`)
	}))
	defer srv.Close()
	oldURL := kiroRefreshURL
	kiroRefreshURL = func(string) string { return srv.URL }
	defer func() { kiroRefreshURL = oldURL }()

	oldPath := kiroAccountPath
	kiroAccountPath = savedPath
	defer func() { kiroAccountPath = oldPath }()
	clearKiroAuthCache()
	defer clearKiroAuthCache()

	// Make persistence fail: the token file's dir becomes read-only after read.
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o700)

	a, err := KiroAuthFor(context.Background(), "", false)
	if err != nil {
		t.Fatalf("refreshed token must still be served: %v", err)
	}
	if a.Token != "new-access" {
		t.Fatal("expected the refreshed access token")
	}
	if a.SaveError == "" {
		t.Fatal("save failure not surfaced on KiroAuth.SaveError")
	}
	if strings.Contains(a.SaveError, "new-access") || strings.Contains(a.SaveError, "new-refresh") {
		t.Fatal("SaveError leaks token values")
	}
}

// sqlLiteral must escape single quotes by doubling them (SQLite standard).
func TestSQLLiteralEscapesSingleQuotes(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"plain", "plain"},
		{"it's", "it''s"},
		{"a'b'c", "a''b''c"},
		{"'", "''"},
		{`x'; DROP TABLE auth_kv; --`, `x''; DROP TABLE auth_kv; --`},
	} {
		if got := sqlLiteral(tc.in); got != tc.want {
			t.Errorf("sqlLiteral(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
