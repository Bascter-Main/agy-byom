# Cross-Platform Guide (Linux / macOS / Windows)

## Default Paths by OS

| Component | Linux | macOS | Windows |
|---|---|---|---|
| Config Vault | `~/.config/agy-byom/config.json` | `~/Library/Application Support/agy-byom/config.json` | `%AppData%\agy-byom\config.json` |
| Telemetry Store | `~/.config/agy-byom/data/metrics.json` | `~/Library/Application Support/agy-byom/data/metrics.json` | `%AppData%\agy-byom\data\metrics.json` |
| OMP Models | `~/.omp/agent/models.yml` | `~/.omp/agent/models.yml` | `%USERPROFILE%\.omp\agent\models.yml` |
| Antigravity CLI Settings | `~/.gemini/antigravity-cli/settings.json` | `~/.gemini/antigravity-cli/settings.json` | `%USERPROFILE%\.gemini\antigravity-cli\settings.json` |
| Antigravity Plugin | `~/.gemini/config/plugins/agy-byom` | `~/.gemini/config/plugins/agy-byom` | `%USERPROFILE%\.gemini\config\plugins\agy-byom` |
| Background Service | `~/.config/systemd/user/agy-byom.service` | `~/Library/LaunchAgents/io.agy.byom.plist` | `%AppData%\Microsoft\Windows\Start Menu\Programs\Startup\agy-byom.vbs` |
| Desktop Hook / Launcher | `~/.config/agy-byom/env.sh` + Shell RC | `~/Library/Application Support/agy-byom/env.sh` + Shell RC | `%AppData%\agy-byom\launch-antigravity.cmd` |

> Set `AGY_BYOM_CONFIG_DIR` to override the config & telemetry directory on any OS.

---

## Linux

1. **Install binary:**
   ```bash
   make install-local
   ```
   Ensure `~/.local/bin` is in your `PATH`.
2. **Import OMP models, install daemon & plugin:**
   ```bash
   agy-byom sync-omp
   agy-byom install
   agy-byom install-plugin
   ```
3. **Inspect service & logs:**
   ```bash
   systemctl --user status agy-byom.service
   journalctl --user -u agy-byom.service -n 50 --no-pager
   ```

---

## macOS (Apple Silicon & Intel)

1. **Build & install binary:**
   ```bash
   go build -trimpath -ldflags="-s -w" -o agy-byom ./cmd/agy-byom
   mkdir -p ~/.local/bin
   install -m 755 agy-byom ~/.local/bin/agy-byom
   ```
2. **Import OMP models, install LaunchAgent & plugin:**
   ```bash
   agy-byom sync-omp
   agy-byom install
   agy-byom install-plugin
   ```
   - `agy-byom install` writes `~/Library/LaunchAgents/io.agy.byom.plist` (XML-escaped for special characters in paths) and loads it via `launchctl bootstrap` (with `launchctl load` fallback).
   - Gateway logs are written to `~/Library/Logs/agy-byom.log`.
3. **Zsh / `$ZDOTDIR` handling:**
   - `sync-antigravity` honors `$ZDOTDIR` when set, backs up existing RC files to `.agy-byom.bak`, writes atomically while preserving file permissions, and restores `AGY_BYOM_ORIG_*` variables in child terminals.

---

## Windows

1. **Prepare binary:**
   Build on Windows (`go build -trimpath -ldflags="-s -w" -o agy-byom.exe .\cmd\agy-byom`) or rename `dist/agy-byom-windows-amd64.exe` to `agy-byom.exe` in a directory on your User `PATH`.
2. **Configure & start background gateway:**
   ```powershell
   agy-byom.exe sync-omp
   agy-byom.exe install
   agy-byom.exe install-plugin
   agy-byom.exe doctor
   ```
   - `install` writes `%APPDATA%\Microsoft\Windows\Start Menu\Programs\Startup\agy-byom.vbs` (runs hidden without a console window) and launches the gateway immediately.
3. **Launch Antigravity Desktop via gateway:**
   - `sync-antigravity` generates `%APPDATA%\agy-byom\launch-antigravity.cmd`, which automatically checks:
     - `%LOCALAPPDATA%\Programs\Antigravity\Antigravity.exe`
     - `%LOCALAPPDATA%\Antigravity\Antigravity.exe`
     - `%ProgramFiles%\Antigravity\Antigravity.exe`
   - Create a shortcut to `launch-antigravity.cmd` to start Antigravity Desktop pre-routed through `http://127.0.0.1:24180` without altering global system environment variables.

---

## Clean Uninstall

```bash
# Remove background service, desktop hooks, and BYOM entries in settings.json:
agy-byom uninstall

# Also purge vault config, telemetry metrics, and the installed plugin:
agy-byom uninstall --purge
```
