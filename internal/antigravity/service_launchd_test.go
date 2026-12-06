package antigravity

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// livePrintOutput mirrors the field layout of real
// `launchctl print gui/<uid>/io.agy.byom` output (captured on macOS 14,
// uid 501); only the identifiers are synthetic.
const livePrintOutput = `gui/501/io.agy.byom = {
	active count = 1
	path = /Users/test/Library/LaunchAgents/io.agy.byom.plist
	type = LaunchAgent
	state = running

	stdout path = /Users/test/Library/Logs/agy-byom.log
	stderr path = /Users/test/Library/Logs/agy-byom.log

	runs = 3
	pid = 8115
	last exit code = 0

	properties = keepalive | runatload | inferred program
}
`

func TestParseLaunchctlPrintLiveLayout(t *testing.T) {
	var st LaunchAgentStatus
	parseLaunchctlPrint(livePrintOutput, &st)
	if st.State != "running" || st.PID != 8115 || st.Runs != 3 || st.LastExitCode != 0 {
		t.Fatalf("scalar fields wrong: %+v", st)
	}
	if !st.KeepAlive || !st.RunAtLoad {
		t.Fatalf("properties not parsed: %+v", st)
	}
	if st.LogPath != "/Users/test/Library/Logs/agy-byom.log" {
		t.Fatalf("log path wrong: %+v", st)
	}
}

func TestParseLaunchctlPrintNonZeroExit(t *testing.T) {
	var st LaunchAgentStatus
	parseLaunchctlPrint("	state = waiting\n	runs = 42\n	last exit code = 1\n	properties = runatload | inferred program\n", &st)
	if st.State != "waiting" || st.Runs != 42 || st.LastExitCode != 1 || st.PID != 0 {
		t.Fatalf("crash-loop snapshot wrong: %+v", st)
	}
	if st.KeepAlive || !st.RunAtLoad {
		t.Fatalf("properties wrong: %+v", st)
	}
}

func TestLaunchAgentStatusNotInstalled(t *testing.T) {
	home := t.TempDir()
	setServiceTestHome(t, home)
	mockServiceRunner(t, func(name string, args ...string) ([]byte, error) {
		if name == "launchctl" && args[0] == "print" {
			return []byte("Could not find service \"io.agy.byom\" in domain for port"), errors.New("exit status 113")
		}
		t.Fatalf("unexpected command: %s %v", name, args)
		return nil, nil
	})
	st := GetLaunchAgentStatus()
	if st.PlistExists || st.Loaded || st.PrintError == "" {
		t.Fatalf("expected absent agent with print error, got %+v", st)
	}
}

func TestLaunchAgentStatusLoadedHealthy(t *testing.T) {
	home := t.TempDir()
	setServiceTestHome(t, home)
	plistPath := filepath.Join(home, "Library", "LaunchAgents", "io.agy.byom.plist")
	if err := os.MkdirAll(filepath.Dir(plistPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plistPath, []byte(buildLaunchAgentPlist("/usr/local/bin/agy-byom", filepath.Join(home, "Library", "Logs", "agy-byom.log"))), 0o644); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(home, "Library", "Logs", "agy-byom.log")
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(logPath, []byte("banner\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	printOut := strings.ReplaceAll(livePrintOutput, "/Users/test", home)
	mockServiceRunner(t, func(name string, args ...string) ([]byte, error) {
		switch {
		case name == "plutil":
			return []byte(plistPath + ": OK\n"), nil
		case name == "launchctl" && args[0] == "print":
			return []byte(printOut), nil
		}
		t.Fatalf("unexpected command: %s %v", name, args)
		return nil, nil
	})
	st := GetLaunchAgentStatus()
	if !st.PlistExists || !st.Loaded || st.State != "running" || st.PID != 8115 {
		t.Fatalf("healthy snapshot wrong: %+v", st)
	}
	if st.LogSizeBytes != int64(len("banner\n")) {
		t.Fatalf("log size wrong: %+v", st)
	}
	// PlistValid depends on plutil existing on the test host (macOS yes,
	// Linux CI no); both outcomes are legitimate, but the error text must
	// explain a skipped lint.
	if !st.PlistValid && st.PlistError != "plutil not available; lint skipped" {
		t.Fatalf("unexpected lint outcome: %+v", st)
	}
}

func TestLaunchAgentStatusPlistLintFailure(t *testing.T) {
	if _, err := os.Stat("/usr/bin/plutil"); err != nil {
		t.Skip("plutil not present; lint-failure path only reachable where LookPath finds it")
	}
	home := t.TempDir()
	setServiceTestHome(t, home)
	plistPath := filepath.Join(home, "Library", "LaunchAgents", "io.agy.byom.plist")
	if err := os.MkdirAll(filepath.Dir(plistPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plistPath, []byte("<plist>truncated"), 0o644); err != nil {
		t.Fatal(err)
	}
	mockServiceRunner(t, func(name string, args ...string) ([]byte, error) {
		switch {
		case name == "plutil":
			return []byte(plistPath + ": Unexpected character < at line 1\n"), errors.New("exit status 1")
		case name == "launchctl" && args[0] == "print":
			return []byte("Could not find service"), errors.New("exit status 113")
		}
		t.Fatalf("unexpected command: %s %v", name, args)
		return nil, nil
	})
	st := GetLaunchAgentStatus()
	if !st.PlistExists || st.PlistValid || !strings.Contains(st.PlistError, "Unexpected character") {
		t.Fatalf("truncated plist not surfaced: %+v", st)
	}
}

func TestUninstallLaunchAgentSuccess(t *testing.T) {
	home := t.TempDir()
	setServiceTestHome(t, home)
	plistPath := filepath.Join(home, "Library", "LaunchAgents", "io.agy.byom.plist")
	if err := os.MkdirAll(filepath.Dir(plistPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plistPath, []byte("plist"), 0o644); err != nil {
		t.Fatal(err)
	}
	uid := strconv.Itoa(os.Getuid())
	var calls [][]string
	mockServiceRunner(t, func(name string, args ...string) ([]byte, error) {
		calls = append(calls, append([]string{name}, args...))
		switch {
		case name == "launchctl" && args[0] == "bootout":
			return nil, nil
		case name == "launchctl" && args[0] == "unload":
			return []byte("Unload failed: 5: Input/output error"), errors.New("exit status 5")
		case name == "launchctl" && args[0] == "print":
			return []byte("Could not find service"), errors.New("exit status 113")
		}
		t.Fatalf("unexpected command: %s %v", name, args)
		return nil, nil
	})
	msg, err := uninstallLaunchAgent(plistPath)
	if err != nil {
		t.Fatalf("uninstall should succeed when job is gone despite unload error: %v", err)
	}
	if !strings.Contains(msg, plistPath) {
		t.Fatalf("msg missing plist path: %q", msg)
	}
	if _, statErr := os.Stat(plistPath); !os.IsNotExist(statErr) {
		t.Fatalf("plist should be removed, stat err = %v", statErr)
	}
	want := [][]string{
		{"launchctl", "bootout", "gui/" + uid, plistPath},
		{"launchctl", "unload", plistPath},
		{"launchctl", "print", "gui/" + uid + "/io.agy.byom"},
	}
	if len(calls) != len(want) {
		t.Fatalf("calls = %#v, want %#v", calls, want)
	}
	for i := range want {
		for j := range want[i] {
			if calls[i][j] != want[i][j] {
				t.Fatalf("call %d = %#v, want %#v", i, calls[i], want[i])
			}
		}
	}
}

func TestUninstallLaunchAgentStillLoadedKeepsPlist(t *testing.T) {
	home := t.TempDir()
	setServiceTestHome(t, home)
	plistPath := filepath.Join(home, "Library", "LaunchAgents", "io.agy.byom.plist")
	if err := os.MkdirAll(filepath.Dir(plistPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plistPath, []byte("plist"), 0o644); err != nil {
		t.Fatal(err)
	}
	mockServiceRunner(t, func(name string, args ...string) ([]byte, error) {
		switch {
		case name == "launchctl" && args[0] == "bootout":
			return []byte("Boot-out failed: 150: Operation not permitted while System Integrity Protection is engaged"), errors.New("exit status 150")
		case name == "launchctl" && args[0] == "unload":
			return []byte("Unload failed: 5: Input/output error"), errors.New("exit status 5")
		case name == "launchctl" && args[0] == "print":
			return []byte(livePrintOutput), nil
		}
		t.Fatalf("unexpected command: %s %v", name, args)
		return nil, nil
	})
	msg, err := uninstallLaunchAgent(plistPath)
	if err == nil {
		t.Fatalf("expected error when job still loaded, got msg=%q", msg)
	}
	if _, statErr := os.Stat(plistPath); statErr != nil {
		t.Fatalf("plist must be kept for retry, stat err = %v", statErr)
	}
	for _, want := range []string{"still loaded", "Boot-out failed: 150", plistPath, "launchctl bootout gui/"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q missing %q", err, want)
		}
	}
}

func TestUninstallLaunchAgentAlreadyAbsentIsSuccess(t *testing.T) {
	home := t.TempDir()
	setServiceTestHome(t, home)
	plistPath := filepath.Join(home, "Library", "LaunchAgents", "io.agy.byom.plist")
	mockServiceRunner(t, func(name string, args ...string) ([]byte, error) {
		if name == "plutil" {
			t.Fatalf("plutil must not run when plist is absent")
		}
		return []byte("Could not find specified service"), errors.New("exit status 113")
	})
	msg, err := uninstallLaunchAgent(plistPath)
	if err != nil || !strings.Contains(msg, plistPath) {
		t.Fatalf("idempotent uninstall failed: msg=%q err=%v", msg, err)
	}
}

func TestInstallLaunchAgentAtomicWritePreservesMode(t *testing.T) {
	home := t.TempDir()
	setServiceTestHome(t, home)
	plistPath := filepath.Join(home, "Library", "LaunchAgents", "io.agy.byom.plist")
	if err := os.MkdirAll(filepath.Dir(plistPath), 0o755); err != nil {
		t.Fatal(err)
	}
	// Pre-existing plist with a user-chosen mode must survive reinstall.
	if err := os.WriteFile(plistPath, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	mockServiceRunner(t, func(name string, args ...string) ([]byte, error) {
		return nil, nil
	})
	if _, err := installLaunchAgent("/usr/local/bin/agy-byom"); err != nil {
		t.Fatalf("installLaunchAgent: %v", err)
	}
	info, err := os.Stat(plistPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("atomic replace lost existing mode: %v", info.Mode().Perm())
	}
	// No temp-file droppings next to the plist.
	entries, err := os.ReadDir(filepath.Dir(plistPath))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".agy-byom-rc-") {
			t.Fatalf("temp file left behind: %s", e.Name())
		}
	}
}
