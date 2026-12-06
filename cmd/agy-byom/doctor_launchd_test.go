package main

import (
	"encoding/json"
	"net/http"
	"runtime"
	"testing"
)

// TestDoctorLaunchdFieldPlatformShape pins the doctor --json contract added
// with the LaunchAgent health checks: a "launchd" key is always present,
// null on non-darwin, an object on darwin. On macOS CI runners the object
// reflects the (absent) agent of the runner user, so only shape is asserted,
// never live pid/runs values.
func TestDoctorLaunchdFieldPlatformShape(t *testing.T) {
	home := cliEnv(t)
	srv := doctorGateway(t, `{"ok":true}`, http.StatusOK)
	defer srv.Close()
	cfgPath := writeVault(t, home, portOf(t, srv.URL), nil)

	stdout, _, err := runCLI(t, func() error { return cmdDoctor([]string{"--config", cfgPath, "--json"}) })
	if err != nil {
		t.Fatalf("doctor --json: %v (%s)", err, stdout)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(stdout), &raw); err != nil {
		t.Fatalf("doctor output not JSON: %v (%s)", err, stdout)
	}
	launchd, ok := raw["launchd"]
	if !ok {
		t.Fatalf("doctor --json missing launchd key: %s", stdout)
	}
	if runtime.GOOS != "darwin" {
		if string(launchd) != "null" {
			t.Fatalf("launchd must be null on %s, got %s", runtime.GOOS, launchd)
		}
		return
	}
	var st struct {
		PlistPath   string `json:"plistPath"`
		PlistExists bool   `json:"plistExists"`
		Loaded      bool   `json:"loaded"`
	}
	if err := json.Unmarshal(launchd, &st); err != nil {
		t.Fatalf("launchd object malformed: %v (%s)", err, launchd)
	}
	if st.PlistPath == "" {
		t.Fatalf("launchd object missing plistPath: %s", launchd)
	}
}
