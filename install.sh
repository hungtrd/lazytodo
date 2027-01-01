#!/bin/sh
# Install lazytodo from GitHub Releases with SHA256 verification.
# Usage:
#   curl -fsSL https://tools.hung.rocks/lazytodo/install.sh | sh
#   LAZYTODO_VERSION=v0.2.0 curl -fsSL https://tools.hung.rocks/lazytodo/install.sh | sh
#   LAZYTODO_INSTALL_DIR=/usr/local/bin curl -fsSL https://tools.hung.rocks/lazytodo/install.sh | sh

set -eu

REPO="hungtrd/lazytodo"
BIN="lazytodo"

fail() {
  printf 'error: %s\n' "$1" >&2
  exit 1
}

need_cmd() {
  command -v "$1" >/dev/null 2>&1 || fail "required command not found: $1"
}

detect_os() {
  case "$(uname -s)" in
    Darwin) printf 'darwin' ;;
    Linux)  printf 'linux' ;;
    *)      fail "unsupported OS: $(uname -s) (supported: darwin, linux)" ;;
  esac
}

detect_arch() {
  case "$(uname -m)" in
    x86_64|amd64)  printf 'amd64' ;;
    arm64|aarch64) printf 'arm64' ;;
    *)             fail "unsupported architecture: $(uname -m) (supported: amd64, arm64)" ;;
  esac
}

resolve_tag() {
  if [ -n "${LAZYTODO_VERSION:-}" ]; then
    case "$LAZYTODO_VERSION" in
      v*) printf '%s' "$LAZYTODO_VERSION" ;;
      *)  printf 'v%s' "$LAZYTODO_VERSION" ;;
    esac
    return
  fi

  effective_url="$(curl -fsSL -o /dev/null -w '%{url_effective}' "https://github.com/${REPO}/releases/latest")" ||
    fail "failed to resolve latest release from GitHub"

  case "$effective_url" in
    */releases/tag/*)
      printf '%s' "${effective_url##*/releases/tag/}"
      ;;
    *)
      fail "no GitHub release found for ${REPO}"
      ;;
  esac
}

sha256_file() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{print $1}'
  else
    fail "neither sha256sum nor shasum found to verify download"
  fi
}

pick_install_dir() {
  if [ -n "${LAZYTODO_INSTALL_DIR:-}" ]; then
    printf '%s' "$LAZYTODO_INSTALL_DIR"
    return
  fi
  if [ -d "/usr/local/bin" ] && [ -w "/usr/local/bin" ]; then
    printf '/usr/local/bin'
    return
  fi
  printf '%s/.local/bin' "$HOME"
}

main() {
  need_cmd curl
  need_cmd tar

  os="$(detect_os)"
  arch="$(detect_arch)"
  tag="$(resolve_tag)"
  version="${tag#v}"

  archive="${BIN}_${version}_${os}_${arch}.tar.gz"
  base_url="${LAZYTODO_RELEASE_BASE_URL:-https://github.com/${REPO}/releases/download/${tag}}"

  tmp_dir="$(mktemp -d)"
  trap 'rm -rf "$tmp_dir"' EXIT INT TERM

  printf 'Downloading %s %s (%s/%s)...\n' "$BIN" "$tag" "$os" "$arch"
  curl -fsSL "${base_url}/${archive}" -o "${tmp_dir}/${archive}" ||
    fail "failed to download ${base_url}/${archive}"
  curl -fsSL "${base_url}/checksums.txt" -o "${tmp_dir}/checksums.txt" ||
    fail "failed to download ${base_url}/checksums.txt"

  expected="$(awk -v f="$archive" '$2 == f {print $1}' "${tmp_dir}/checksums.txt")"
  [ -n "$expected" ] || fail "checksum for ${archive} not found in checksums.txt"

  actual="$(sha256_file "${tmp_dir}/${archive}")"
  [ "$actual" = "$expected" ] || fail "checksum mismatch for ${archive} (expected ${expected}, got ${actual})"

  tar -xzf "${tmp_dir}/${archive}" -C "$tmp_dir" "$BIN" ||
    fail "failed to extract ${BIN} from ${archive}"

  install_dir="$(pick_install_dir)"
  mkdir -p "$install_dir"
  install_path="${install_dir}/${BIN}"

  cp "${tmp_dir}/${BIN}" "$install_path"
  chmod 755 "$install_path"

  printf 'Installed %s to %s\n' "$("$install_path" version 2>/dev/null || printf '%s %s' "$BIN" "$tag")" "$install_path"

  case ":${PATH}:" in
    *":${install_dir}:"*) ;;
    *)
      printf '\nAdd %s to your PATH:\n  export PATH="%s:$PATH"\n' "$install_dir" "$install_dir"
      ;;
  esac

  printf '\nUsing a coding agent? Add the lazytodo skill:\n  %s skill install\n' "$BIN"
}

main "$@"
