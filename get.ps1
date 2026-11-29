# agy-byom one-liner installer (Windows PowerShell).
#
#   irm https://raw.githubusercontent.com/minhdevtry/agy-byom/main/get.ps1 | iex
#
# Downloads the latest release binary (no Go needed), installs the background
# service + Antigravity integration and the BYOM Studio plugin.
#
# Env overrides: $env:AGY_BYOM_VERSION (pin a tag, default: latest)

$ErrorActionPreference = "Stop"
$Repo = "minhdevtry/agy-byom"
$BinDir = Join-Path $env:LOCALAPPDATA "agy-byom\bin"
$BinPath = Join-Path $BinDir "agy-byom.exe"

$Arch = if ([Environment]::Is64BitOperatingSystem) {
    if ($env:PROCESSOR_ARCHITECTURE -eq "ARM64") { "arm64" } else { "amd64" }
} else { throw "32-bit Windows is not supported." }

if ($env:AGY_BYOM_VERSION) {
    $BaseUrl = "https://github.com/$Repo/releases/download/$($env:AGY_BYOM_VERSION)"
    $Tag = $env:AGY_BYOM_VERSION
} else {
    $BaseUrl = "https://github.com/$Repo/releases/latest/download"
    $Tag = "latest"
}
$Asset = "agy-byom-windows-$Arch.exe"

Write-Host "==> Installing agy-byom ($Tag, windows/$Arch)..."
New-Item -ItemType Directory -Force -Path $BinDir | Out-Null
$Tmp = Join-Path $env:TEMP "agy-byom-download.exe"

try {
    Invoke-WebRequest -Uri "$BaseUrl/$Asset" -OutFile $Tmp -UseBasicParsing
    try {
        $Sums = (Invoke-WebRequest -Uri "$BaseUrl/SHA256SUMS.txt" -UseBasicParsing).Content
        $Line = ($Sums -split "`n") | Where-Object { $_ -match [regex]::Escape($Asset) } | Select-Object -First 1
        if ($Line) {
            $Expected = ($Line -split "\s+")[0].Trim().ToLower()
            $Actual = (Get-FileHash $Tmp -Algorithm SHA256).Hash.ToLower()
            if ($Actual -ne $Expected) { throw "Checksum mismatch for $Asset - aborting." }
            Write-Host "Checksum verified"
        }
    } catch [System.Net.WebException] { }
    Move-Item -Force $Tmp $BinPath
    Write-Host "Downloaded release binary: $BinPath"
} catch {
    Remove-Item -Force $Tmp -ErrorAction SilentlyContinue
    throw "Could not download $Asset. If no release exists yet, clone the repo and run install.ps1 (requires Go 1.26+). Original error: $_"
}

# Add BinDir to User PATH if missing
$UserPath = [Environment]::GetEnvironmentVariable("Path", "User")
if (($UserPath -split ";") -notcontains $BinDir) {
    [Environment]::SetEnvironmentVariable("Path", "$UserPath;$BinDir", "User")
    $env:Path = "$env:Path;$BinDir"
    Write-Host "Added $BinDir to user PATH (restart terminals to pick it up)"
}

Write-Host "==> Installing background service & Antigravity integration..."
& $BinPath install --sync
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "==> Installing BYOM Studio plugin..."
& $BinPath install-plugin
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "==> Running diagnostics..."
& $BinPath doctor

Write-Host ""
Write-Host "Ready!"
Write-Host "  1. Open Antigravity (App 2.0 or IDE) -> BYOM Studio sidecar (or http://127.0.0.1:24180/ui/)"
Write-Host "  2. Add a provider, paste Base URL & API key, fetch models, Save & Apply."
Write-Host "  3. Restart Antigravity once - your models appear in the picker + Executor slot."