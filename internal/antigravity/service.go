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
		plistPath := filepath.Join(home, "Library", "LaunchAgents", "io.agy.byom.plist")
		uid := strconv.Itoa(os.Getuid())
		_ = exec.Command("launchctl", "bootout", "gui/"+uid, plistPath).Run()
		_ = exec.Command("launchctl", "unload", plistPath).Run()
		_ = os.Remove(plistPath)
		return "Removed LaunchAgent: " + plistPath, nil
	case "windows":
		appData := os.Getenv("APPDATA")
		vbsPath := filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "Startup", "agy-byom.vbs")
		_ = os.Remove(vbsPath)
		return "Removed Windows Startup launcher: " + vbsPath + " (stop any running agy-byom.exe from Task Manager if needed)", nil
	default:
		return "", fmt.Errorf("unsupported OS %q", runtime.GOOS)
	}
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
	if err := exec.Command("systemctl", "--user", "daemon-reload").Run(); err == nil {
		_ = exec.Command("systemctl", "--user", "enable", "--now", "agy-byom.service").Run()
		_ = exec.Command("systemctl", "--user", "restart", "agy-byom.service").Run()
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
	_ = os.MkdirAll(logDir, 0o755)
	logPath := filepath.Join(logDir, "agy-byom.log")
	plistPath := filepath.Join(dir, "io.agy.byom.plist")
	content := buildLaunchAgentPlist(absBin, logPath)
	if err := os.WriteFile(plistPath, []byte(content), 0o644); err != nil {
		return "", err
	}
	uid := strconv.Itoa(os.Getuid())
	_ = exec.Command("launchctl", "bootout", "gui/"+uid, plistPath).Run()
	_ = exec.Command("launchctl", "unload", plistPath).Run()
	if err := exec.Command("launchctl", "bootstrap", "gui/"+uid, plistPath).Run(); err != nil {
		_ = exec.Command("launchctl", "load", plistPath).Run()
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
