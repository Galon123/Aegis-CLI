#!/usr/bin/env bash
set -euo pipefail

REPO="Galon123/Aegis-CLI"
BIN_NAME="aegis"
INSTALL_DIR="${INSTALL_DIR:-/usr/local/bin}"

TMP_DIR="$(mktemp -d)"
cleanup() {
  rm -rf "$TMP_DIR"
}
trap cleanup EXIT

detect_platform() {
  local os arch
  os="$(uname -s)"
  arch="$(uname -m)"

  case "$os" in
    Linux)  GOOS="linux" ;;
    Darwin) GOOS="darwin" ;;
    *)
      echo "Error: Unsupported OS '$os'. Use a Windows release archive or build from source." >&2
      exit 1
      ;;
  esac

  case "$arch" in
    x86_64|amd64)  GOARCH="amd64" ;;
    arm64|aarch64) GOARCH="arm64" ;;
    *)
      echo "Error: Unsupported architecture '$arch'." >&2
      exit 1
      ;;
  esac
}

resolve_version() {
  if [ "${1:-}" != "" ]; then
    VERSION="$1"
    return
  fi

  VERSION="$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" \
    | grep -m1 '"tag_name":' \
    | sed -E 's/.*"([^"]+)".*/\1/')"

  if [ -z "$VERSION" ]; then
    echo "Error: Could not determine latest release version for ${REPO}." >&2
    exit 1
  fi
}

download_and_extract() {
  local archive="aegis_${VERSION}_${GOOS}_${GOARCH}.tar.gz"
  local url="https://github.com/${REPO}/releases/download/${VERSION}/${archive}"

  echo "Downloading ${archive}..."
  curl -fsSL "$url" -o "${TMP_DIR}/${archive}"
  tar -xzf "${TMP_DIR}/${archive}" -C "$TMP_DIR"

  if [ ! -f "${TMP_DIR}/${BIN_NAME}" ]; then
    echo "Error: '${BIN_NAME}' binary not found inside ${archive}." >&2
    exit 1
  fi
}

install_binary() {
  chmod +x "${TMP_DIR}/${BIN_NAME}"

  if [ -w "$INSTALL_DIR" ]; then
    mv "${TMP_DIR}/${BIN_NAME}" "${INSTALL_DIR}/${BIN_NAME}"
  elif command -v sudo >/dev/null 2>&1; then
    sudo mkdir -p "$INSTALL_DIR"
    sudo mv "${TMP_DIR}/${BIN_NAME}" "${INSTALL_DIR}/${BIN_NAME}"
  else
    INSTALL_DIR="${HOME}/.local/bin"
    mkdir -p "$INSTALL_DIR"
    mv "${TMP_DIR}/${BIN_NAME}" "${INSTALL_DIR}/${BIN_NAME}"
  fi

  echo "Installed ${BIN_NAME} (${VERSION}) to ${INSTALL_DIR}/${BIN_NAME}"
}

check_path() {
  case ":$PATH:" in
    *":${INSTALL_DIR}:"*)
      echo "${INSTALL_DIR} is already in your PATH."
      ;;
    *)
      echo ""
      echo "Warning: ${INSTALL_DIR} is not currently in your PATH."
      echo "Add it to your shell config before running '${BIN_NAME}':"
      echo "  bash / zsh : export PATH=\"${INSTALL_DIR}:\$PATH\""
      echo "  fish       : fish_add_path ${INSTALL_DIR}"
      ;;
  esac
}

main() {
  detect_platform
  resolve_version "${1:-}"
  download_and_extract
  install_binary
  check_path
}

main "${1:-}"