#!/bin/sh
set -eu

BINARY_NAME="aegis"
INSTALL_DIR="/usr/local/bin"

cleanup() {
    rm -f "$BINARY_NAME"
}
trap cleanup EXIT

if ! command -v go >/dev/null 2>&1; then
    echo "Error: 'go' is not installed or not in PATH." >&2
    exit 1
fi

echo "Building $BINARY_NAME..."
CGO_ENABLED=0 go build -ldflags="-s -w" -o "$BINARY_NAME" .

echo "Installing to $INSTALL_DIR/$BINARY_NAME..."
if [ -w "$INSTALL_DIR" ]; then
    cp "$BINARY_NAME" "$INSTALL_DIR/$BINARY_NAME"
    chmod 0755 "$INSTALL_DIR/$BINARY_NAME"
else
    sudo cp "$BINARY_NAME" "$INSTALL_DIR/$BINARY_NAME"
    sudo chmod 0755 "$INSTALL_DIR/$BINARY_NAME"
fi

case ":$PATH:" in
    *":$INSTALL_DIR:"*) ;;
    *) echo "Warning: $INSTALL_DIR is not in your PATH. Add it to your shell rc file." ;;
esac

echo "Installed $BINARY_NAME successfully."