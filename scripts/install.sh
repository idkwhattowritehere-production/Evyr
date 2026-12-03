#!/bin/sh
# Evyr installer: downloads the latest release binary and registers it as a
# console command, so typing `evyr` launches the TUI from anywhere.
#
#   ./install.sh            install to ~/.local/bin (no root required)
#   ./install.sh --system   install to /usr/local/bin (uses sudo)
#
# Only linux-amd64 releases are published at the moment.

set -eu

REPO="idkwhattowritehere-production/Evyr"
ASSET="evyr"

if [ "${1:-}" = "--system" ]; then
    DEST="/usr/local/bin"
    SUDO="sudo"
else
    DEST="$HOME/.local/bin"
    SUDO=""
fi

mkdir -p "$DEST"

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

echo "Fetching the latest Evyr release..."
URL="https://api.github.com/repos/$REPO/releases/latest"
if command -v curl >/dev/null 2>&1; then
    DOWNLOAD="$(curl -fsSL "$URL" | grep -o "https://[^\"]*/$ASSET\"" | head -1 | sed 's/"$//')"
else
    DOWNLOAD="$(wget -qO- "$URL" | grep -o "https://[^\"]*/$ASSET\"" | head -1 | sed 's/"$//')"
fi
if [ -z "$DOWNLOAD" ]; then
    echo "error: could not find the latest release asset" >&2
    exit 1
fi

if command -v curl >/dev/null 2>&1; then
    curl -fsSL -o "$TMP/$ASSET" "$DOWNLOAD"
else
    wget -qO "$TMP/$ASSET" "$DOWNLOAD"
fi
chmod +x "$TMP/$ASSET"

$SUDO install -m 0755 "$TMP/$ASSET" "$DEST/$ASSET"
echo "Installed to $DEST/$ASSET"

case ":$PATH:" in
    *":$DEST:"*) ;;
    *)
        echo
        echo "NOTE: $DEST is not in your PATH. Add this to your shell profile"
        echo "(~/.bashrc, ~/.zshrc, etc.) and restart the terminal:"
        echo
        echo "  export PATH=\"\$PATH:$DEST\""
        ;;
esac

echo
echo "Done. Run the client with:  evyr"
