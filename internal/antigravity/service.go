package antigravity

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// InstallService installs agy-byom as a user-level background daemon for the
// current OS (Linux systemd --user, macOS LaunchAgent, Windows Startup script).
func InstallService(binaryPath string) (string, error) {
	if binaryPath == "" {
		exe, err := os.Executable()
		if err != nil {
			return "", err
		}
		binaryPath = exe
	}
	absBin, err := filepath.Abs(binaryPath)
	if err != nil {
		return "", err
	}

	switch runtime.GOOS {
	case "linux":
		return installSystemdUser(absBin)
	case "darwin":
		return installLaunchAgent(absBin)
	case "windows":
		return installWindowsStartup(absBin)
	default:
		return "", fmt.Errorf("unsupported OS %q for automatic service installation", runtime.GOOS)
	}
}

func UninstallService() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	switch runtime.GOOS {
	case "linux":
		_ = exec.Command("systemctl", "--user", "disable", "--now", "agy-byom.service").Run()
		unitPath := filepath.Join(home, ".config", "systemd", "user", "agy-byom.service")
		_ = os.Remove(unitPath)
		_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
		return "Removed systemd --user unit: " + unitPath, nil
	case "darwin":
		return uninstallLaunchAgent(filepath.Join(home, "Library", "LaunchAgents", "io.agy.byom.plist"))
	case "windows":
		appData := os.Getenv("APPDATA")
		vbsPath := filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "Startup", "agy-byom.vbs")
		_ = os.Remove(vbsPath)
		return "Removed Windows Startup launcher: " + vbsPath + " (stop any running agy-byom.exe from Task Manager if needed)", nil
	default:
		return "", fmt.Errorf("unsupported OS %q", runtime.GOOS)
	}
}

// uninstallLaunchAgent boots the agent out of the GUI domain, removes the
// plist, and surfaces failures instead of reporting a removal that did not
// happen. Teardown errors are tolerated only when the job is already gone;
// if the job is still loaded after teardown, the plist is kept so the user
// can retry (bootout needs the plist path).
func uninstallLaunchAgent(plistPath string) (string, error) {
	uid := strconv.Itoa(os.Getuid())
	bootOut, bootErr := runServiceCmd("launchctl", "bootout", "gui/"+uid, plistPath)
	loadOut, loadErr := runServiceCmd("launchctl", "unload", plistPath)
	if _, printErr := runServiceCmd("launchctl", "print", "gui/"+uid+"/io.agy.byom"); printErr == nil {
		return "", fmt.Errorf(
			"LaunchAgent io.agy.byom is still loaded (bootout: %v: %s; unload: %v: %s); kept plist at %s; retry from a logged-in macOS GUI session or run \"launchctl bootout gui/%s %s\" manually",
			bootErr, formatServiceCmdOutput(bootOut), loadErr, formatServiceCmdOutput(loadOut), plistPath, uid, plistPath,
		)
	}
	if err := os.Remove(plistPath); err != nil && !os.IsNotExist(err) {
		return "", fmt.Errorf("LaunchAgent stopped, but removing %s failed: %w", plistPath, err)
	}
	return "Removed LaunchAgent: " + plistPath, nil
}

// LaunchAgentStatus is a read-only snapshot of the io.agy.byom LaunchAgent
// for `doctor`. It never loads, unloads, or otherwise mutates launchd state.
type LaunchAgentStatus struct {
	PlistPath    string `json:"plistPath"`
	PlistExists  bool   `json:"plistExists"`
	PlistValid   bool   `json:"plistValid"`
	PlistError   string `json:"plistError,omitempty"`
	Loaded       bool   `json:"loaded"`
	State        string `json:"state,omitempty"`
	PID          int    `json:"pid,omitempty"`
	Runs         int    `json:"runs,omitempty"`
	LastExitCode int    `json:"lastExitCode"`
	KeepAlive    bool   `json:"keepAlive"`
	RunAtLoad    bool   `json:"runAtLoad"`
	LogPath      string `json:"logPath,omitempty"`
	LogSizeBytes int64  `json:"logSizeBytes,omitempty"`
	PrintError   string `json:"printError,omitempty"`
	Note         string `json:"note,omitempty"`
}

// GetLaunchAgentStatus inspects the on-disk plist and `launchctl print`
// output. plutil is used for linting when available; otherwise the check is
// skipped (PlistValid stays false with an explanatory PlistError) so the
// function also behaves sanely on non-macOS hosts and minimal systems.
func GetLaunchAgentStatus() LaunchAgentStatus {
	home, err := os.UserHomeDir()
	if err != nil {
		return LaunchAgentStatus{Note: err.Error()}
	}
	return launchAgentStatus(filepath.Join(home, "Library", "LaunchAgents", "io.agy.byom.plist"))
}

func launchAgentStatus(plistPath string) LaunchAgentStatus {
	st := LaunchAgentStatus{PlistPath: plistPath}
	if _, err := os.Stat(plistPath); err == nil {
		st.PlistExists = true
		if _, lookErr := exec.LookPath("plutil"); lookErr != nil {
			st.PlistError = "plutil not available; lint skipped"
		} else if out, lintErr := runServiceCmd("plutil", "-lint", plistPath); lintErr != nil {
			st.PlistError = formatServiceCmdOutput(out)
		} else {
			st.PlistValid = true
		}
	}
	uid := strconv.Itoa(os.Getuid())
	out, err := runServiceCmd("launchctl", "print", "gui/"+uid+"/io.agy.byom")
	if err != nil {
		st.PrintError = formatServiceCmdOutput(out)
		return st
	}
	st.Loaded = true
	parseLaunchctlPrint(string(out), &st)
	if st.LogPath != "" {
		if info, statErr := os.Stat(st.LogPath); statErr == nil {
			st.LogSizeBytes = info.Size()
		}
	}
	return st
}

// parseLaunchctlPrint extracts the fields doctor reports from
// `launchctl print gui/<uid>/io.agy.byom` output.
func parseLaunchctlPrint(out string, st *LaunchAgentStatus) {
	for _, line := range strings.Split(out, "\n") {
		key, val, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		key, val = strings.TrimSpace(key), strings.TrimSpace(val)
		switch key {
		case "state":
			st.State = val
		case "pid":
			st.PID, _ = strconv.Atoi(val)
		case "runs":
			st.Runs, _ = strconv.Atoi(val)
		case "last exit code":
			st.LastExitCode, _ = strconv.Atoi(val)
		case "stdout path":
			st.LogPath = val
		case "properties":
			for _, p := range strings.Split(val, "|") {
				switch strings.TrimSpace(p) {
				case "keepalive":
					st.KeepAlive = true
				case "runatload":
					st.RunAtLoad = true
				}
			}
		}
	}
}

var runServiceCmd = func(name string, args ...string) ([]byte, error) {
	return exec.Command(name, args...).CombinedOutput()
}

func formatServiceCmdOutput(out []byte) string {
	return strings.Join(strings.Fields(strings.TrimSpace(string(out))), " ")
}

func wrapServiceCmdErr(unitKind, path, cmdDesc string, out []byte, err error, hint string) error {
	if detail := formatServiceCmdOutput(out); detail != "" {
		return fmt.Errorf("wrote %s at %s, but %q failed (%w: %s); %s", unitKind, path, cmdDesc, err, detail, hint)
	}
	return fmt.Errorf("wrote %s at %s, but %q failed (%w); %s", unitKind, path, cmdDesc, err, hint)
}

func installSystemdUser(absBin string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	unitDir := filepath.Join(home, ".config", "systemd", "user")
	if err := os.MkdirAll(unitDir, 0o755); err != nil {
		return "", err
	}
	unitPath := filepath.Join(unitDir, "agy-byom.service")
	content := fmt.Sprintf(`[Unit]
Description=Antigravity BYOM Local Gateway (agy-byom)
After=network-online.target

[Service]
Type=simple
ExecStart=%s serve
Restart=on-failure
RestartSec=3
NoNewPrivileges=true
PrivateTmp=true

[Install]
WantedBy=default.target
`, quoteSystemdArg(absBin))
	if err := os.WriteFile(unitPath, []byte(content), 0o644); err != nil {
		return "", err
	}
	if out, err := runServiceCmd("systemctl", "--user", "daemon-reload"); err != nil {
		return "", wrapServiceCmdErr(
			"systemd user unit",
			unitPath,
			"systemctl --user daemon-reload",
			out,
			err,
			`ensure a systemd --user session is active or start the gateway manually with "agy-byom serve"`,
		)
	}
	if out, err := runServiceCmd("systemctl", "--user", "enable", "agy-byom.service"); err != nil {
		return "", wrapServiceCmdErr(
			"systemd user unit",
			unitPath,
			"systemctl --user enable agy-byom.service",
			out,
			err,
			`check "systemctl --user status agy-byom.service" or start the gateway manually with "agy-byom serve"`,
		)
	}
	if out, err := runServiceCmd("systemctl", "--user", "restart", "agy-byom.service"); err != nil {
		return "", wrapServiceCmdErr(
			"systemd user unit",
			unitPath,
			"systemctl --user restart agy-byom.service",
			out,
			err,
			`check "systemctl --user status agy-byom.service" and "journalctl --user -u agy-byom.service", or start the gateway manually with "agy-byom serve"`,
		)
	}
	return fmt.Sprintf("Installed and enabled systemd user service at %s", unitPath), nil
}

func installLaunchAgent(absBin string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, "Library", "LaunchAgents")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	logDir := filepath.Join(home, "Library", "Logs")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return "", err
	}
	logPath := filepath.Join(logDir, "agy-byom.log")
	plistPath := filepath.Join(dir, "io.agy.byom.plist")
	content := buildLaunchAgentPlist(absBin, logPath)
	// Atomic replace so a crash mid-write can never leave a truncated plist
	// that launchd silently refuses to load at next login.
	if err := writeFileAtomicPreserveMode(plistPath, []byte(content), 0o644); err != nil {
		return "", err
	}
	uid := strconv.Itoa(os.Getuid())
	// Best-effort teardown of any previously loaded agent before bootstrapping.
	_, _ = runServiceCmd("launchctl", "bootout", "gui/"+uid, plistPath)
	_, _ = runServiceCmd("launchctl", "unload", plistPath)
	if bootOut, bootErr := runServiceCmd("launchctl", "bootstrap", "gui/"+uid, plistPath); bootErr != nil {
		if loadOut, loadErr := runServiceCmd("launchctl", "load", plistPath); loadErr != nil {
			bootDesc := bootErr.Error()
			if d := formatServiceCmdOutput(bootOut); d != "" {
				bootDesc = fmt.Sprintf("%v: %s", bootErr, d)
			}
			if d := formatServiceCmdOutput(loadOut); d != "" {
				return "", fmt.Errorf(
					"wrote LaunchAgent plist at %s (logs: %s), but launchctl failed (bootstrap: %s; load fallback: %w: %s); run \"launchctl bootstrap gui/%s %s\" from a logged-in macOS GUI session or start the gateway manually with \"agy-byom serve\"",
					plistPath, logPath, bootDesc, loadErr, d, uid, plistPath,
				)
			}
			return "", fmt.Errorf(
				"wrote LaunchAgent plist at %s (logs: %s), but launchctl failed (bootstrap: %s; load fallback: %w); run \"launchctl bootstrap gui/%s %s\" from a logged-in macOS GUI session or start the gateway manually with \"agy-byom serve\"",
				plistPath, logPath, bootDesc, loadErr, uid, plistPath,
			)
		}
	}
	return fmt.Sprintf("Installed and loaded LaunchAgent at %s (logs: %s)", plistPath, logPath), nil
}

func buildLaunchAgentPlist(absBin, logPath string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>io.agy.byom</string>
  <key>ProgramArguments</key>
  <array>
    <string>%s</string>
    <string>serve</string>
  </array>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
  <key>StandardOutPath</key><string>%s</string>
  <key>StandardErrorPath</key><string>%s</string>
</dict>
</plist>
`, xmlEscape(absBin), xmlEscape(logPath), xmlEscape(logPath))
}

func installWindowsStartup(absBin string) (string, error) {
	appData := os.Getenv("APPDATA")
	if strings.TrimSpace(appData) == "" {
		return "", fmt.Errorf("APPDATA environment variable not set")
	}
	dir := filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "Startup")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	vbsPath := filepath.Join(dir, "agy-byom.vbs")
	content := buildWindowsStartupVBS(absBin)
	if err := os.WriteFile(vbsPath, []byte(content), 0o644); err != nil {
		return "", err
	}
	// Start background gateway immediately so Windows users don't need to log out/in first.
	if err := exec.Command("wscript.exe", vbsPath).Start(); err != nil {
		_ = exec.Command(absBin, "serve").Start()
	}
	return fmt.Sprintf("Installed and started Windows Startup launcher at %s", vbsPath), nil
}

func buildWindowsStartupVBS(absBin string) string {
	escaped := strings.ReplaceAll(absBin, `"`, `""`)
	return fmt.Sprintf("Set WshShell = CreateObject(\"WScript.Shell\")\r\nWshShell.Run \"\"\"%s\"\" serve\", 0, False\r\n", escaped)
}

func quoteSystemdArg(s string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	return `"` + replacer.Replace(s) + `"`
}

func xmlEscape(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	return buf.String()
}
