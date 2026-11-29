#!/usr/bin/env bash
set -euo pipefail

# agy-byom one-liner installer (Linux / macOS).
#
#   curl -fsSL https://raw.githubusercontent.com/minhdevtry/agy-byom/main/get.sh | bash
#
# Downloads the latest release binary (no Go toolchain needed), installs the
# background service + Antigravity integration (App 2.0, IDE, CLI), and the
# BYOM Studio plugin (embedded in the binary). Falls back to a source build
# only when no release binary matches this platform and Go is available.
#
# Env overrides:
#   AGY_BYOM_VERSION   pin a release tag (default: latest)
#   AGY_BYOM_BIN_DIR   install dir (default: ~/.local/bin)

REPO="minhdevtry/agy-byom"
BIN_DIR="${AGY_BYOM_BIN_DIR:-${HOME}/.local/bin}"
BIN_PATH="${BIN_DIR}/agy-byom"

say() { printf '%s\n' "$*"; }
die() { printf 'Error: %s\n' "$*" >&2; exit 1; }

command -v curl >/dev/null 2>&1 || die "curl is required."

OS="$(uname -s)"
ARCH="$(uname -m)"
case "${OS}" in
  Linux)  OS=linux ;;
  Darwin) OS=darwin ;;
  *) die "Unsupported OS: ${OS}. On Windows use install.ps1 from the repo." ;;
esac
case "${ARCH}" in
  x86_64|amd64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) die "Unsupported architecture: ${ARCH}" ;;
esac

if [[ -n "${AGY_BYOM_VERSION:-}" ]]; then
  TAG="${AGY_BYOM_VERSION}"
  BASE_URL="https://github.com/${REPO}/releases/download/${TAG}"
else
  TAG="latest"
  BASE_URL="https://github.com/${REPO}/releases/latest/download"
fi
ASSET="agy-byom-${OS}-${ARCH}"

say "==> Installing agy-byom (${TAG}, ${OS}/${ARCH})..."
mkdir -p "${BIN_DIR}"
TMP_FILE="$(mktemp)"
trap 'rm -f "${TMP_FILE}"' EXIT

if curl -fsSL --retry 2 -o "${TMP_FILE}" "${BASE_URL}/${ASSET}"; then
  # Verify checksum when the release publishes SHA256SUMS.txt.
  if SUMS="$(curl -fsSL "${BASE_URL}/SHA256SUMS.txt" 2>/dev/null)"; then
    EXPECTED="$(printf '%s\n' "${SUMS}" | awk -v a="${ASSET}" '$2 == a || $2 == "*"a {print $1; exit}')"
    if [[ -n "${EXPECTED}" ]]; then
      ACTUAL="$(sha256sum "${TMP_FILE}" 2>/dev/null | awk '{print $1}')"
      [[ -z "${ACTUAL}" ]] && ACTUAL="$(shasum -a 256 "${TMP_FILE}" | awk '{print $1}')"
      [[ "${ACTUAL}" == "${EXPECTED}" ]] || die "Checksum mismatch for ${ASSET} — aborting."
      say "✓ Checksum verified"
    fi
  fi
  install -m 755 "${TMP_FILE}" "${BIN_PATH}"
  say "✓ Downloaded release binary: ${BIN_PATH}"
else
  say "No prebuilt binary for ${OS}/${ARCH} — trying a source build..."
  command -v go >/dev/null 2>&1 || die "No release binary and Go is not installed. Install Go 1.26+ from https://go.dev/dl/ and re-run."
  command -v git >/dev/null 2>&1 || die "git is required for the source fallback."
  SRC_DIR="$(mktemp -d)"
  trap 'rm -rf "${SRC_DIR}" "${TMP_FILE}"' EXIT
  git clone --depth 1 "https://github.com/${REPO}.git" "${SRC_DIR}"
  (cd "${SRC_DIR}" && go build -trimpath -ldflags="-s -w" -o "${BIN_PATH}" ./cmd/agy-byom)
  chmod 755 "${BIN_PATH}"
  say "✓ Built from source: ${BIN_PATH}"
fi

say "==> Installing background service & Antigravity integration (App 2.0 / IDE / CLI)..."
"${BIN_PATH}" install --sync

say "==> Installing BYOM Studio plugin..."
"${BIN_PATH}" install-plugin

say "==> Running diagnostics..."
"${BIN_PATH}" doctor || true

say ""
say "Ready!"
say "  1. Open Antigravity (App 2.0 or IDE) -> BYOM Studio sidecar"
say "     (or open http://127.0.0.1:24180/ui/ in any browser)"
say "  2. Add a provider, paste Base URL & API key, fetch models, Save & Apply."
say "  3. Restart Antigravity once — your models appear in the picker + Executor slot."
if [[ ":${PATH}:" != *":${BIN_DIR}:"* ]]; then
  say ""
  say "Note: add ${BIN_DIR} to PATH to run \`agy-byom\` from a terminal:"
  say "  export PATH=\"${BIN_DIR}:\$PATH\""
fi