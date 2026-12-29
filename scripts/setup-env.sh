#!/usr/bin/env bash
set -euo pipefail

# Ensure non-interactive bash shells still pick up PATH exports from ~/.bashrc.
if [ -f "$HOME/.bashrc" ]; then
  sed -i '/case \$- in/,/esac/d' "$HOME/.bashrc" 2>/dev/null || true
fi
PATH_EXPORT='export PATH="$HOME/.local/go/bin:$HOME/go/bin:$HOME/.local/bin:$PATH"'
touch "$HOME/.bashrc"
grep -qxF "$PATH_EXPORT" "$HOME/.bashrc" || echo "$PATH_EXPORT" >> "$HOME/.bashrc"
export PATH="$HOME/.local/go/bin:$HOME/go/bin:$HOME/.local/bin:$PATH"

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

has_go_126() {
  command -v go >/dev/null 2>&1 || return 1
  local raw ver major rest minor
  raw="$(GOTOOLCHAIN=local go version 2>/dev/null)" || return 1
  ver="$(echo "$raw" | awk '{print $3}')"
  ver="${ver#go}"
  major="${ver%%.*}"
  rest="${ver#*.}"
  minor="${rest%%.*}"
  [[ "$major" =~ ^[0-9]+$ && "$minor" =~ ^[0-9]+$ ]] || return 1
  [ "$major" -gt 1 ] || { [ "$major" -eq 1 ] && [ "$minor" -ge 26 ]; }
}

install_go_126() {
  if has_go_126; then
    echo "[setup] Go >= 1.26 already installed: $(go version)"
    return 0
  fi

  if ! curl -fsSI --max-time 5 "https://go.dev/VERSION?m=text" >/dev/null 2>&1; then
    echo "[setup] Cannot reach go.dev; skipping Go 1.26 install."
    echo "[setup] To install Go 1.26 and fetch Go modules, allow these hosts:"
    echo "[setup]   go.dev, dl.google.com, proxy.golang.org, sum.golang.org, storage.googleapis.com"
    return 0
  fi

  local arch os go_ver tarball url tmpdir
  case "$(uname -m)" in
    x86_64|amd64) arch="amd64" ;;
    aarch64|arm64) arch="arm64" ;;
    *) echo "[setup] Unsupported architecture: $(uname -m)" >&2; return 1 ;;
  esac
  os="linux"

  go_ver="$(curl -fsSL "https://go.dev/dl/?mode=json" | jq -r '[.[] | select(.version | startswith("go1.26."))][0].version // empty')"
  if [ -z "$go_ver" ]; then
    echo "[setup] Could not determine latest go1.26.x release from go.dev."
    return 0
  fi

  tarball="${go_ver}.${os}-${arch}.tar.gz"
  url="https://go.dev/dl/${tarball}"
  tmpdir="$(mktemp -d)"
  trap 'rm -rf "$tmpdir"' RETURN

  echo "[setup] Downloading ${url}..."
  curl -fsSL "$url" -o "${tmpdir}/${tarball}"
  mkdir -p "$HOME/.local"
  rm -rf "$HOME/.local/go"
  tar -C "$HOME/.local" -xzf "${tmpdir}/${tarball}"
  echo "[setup] Installed $(go version) to $HOME/.local/go"
}

install_go_126

if curl -fsSI --max-time 5 "https://proxy.golang.org" >/dev/null 2>&1; then
  if ! command -v golangci-lint >/dev/null 2>&1; then
    echo "[setup] Installing golangci-lint v2..."
    go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest
  fi
  if ! command -v gopls >/dev/null 2>&1; then
    echo "[setup] Installing gopls..."
    go install golang.org/x/tools/gopls@latest
  fi
  if [ -f "go.sum" ]; then
    echo "[setup] Downloading Go modules..."
    go mod download
  else
    echo "[setup] go.sum not found yet; run 'go mod tidy' once Go 1.26 is active."
  fi
else
  echo "[setup] Cannot reach proxy.golang.org; skipping go install / go mod download."
  echo "[setup] Required hosts: go.dev, dl.google.com, proxy.golang.org, sum.golang.org, storage.googleapis.com"
fi

echo "[setup] Toolchain summary:"
if command -v go >/dev/null 2>&1; then echo "  go: $(GOTOOLCHAIN=local go version)"; else echo "  go: missing"; fi
if command -v golangci-lint >/dev/null 2>&1; then echo "  golangci-lint: $(golangci-lint --version | head -n1)"; else echo "  golangci-lint: not installed"; fi
if command -v gopls >/dev/null 2>&1; then echo "  gopls: installed ($(command -v gopls))"; else echo "  gopls: not installed"; fi
