#!/usr/bin/env bash
# Install dcord from the latest GitHub release.
#
#   curl -fsSL https://github.com/menearmenear/dcord/releases/latest/download/install.sh | sudo bash
#
# The package is downloaded to a temporary directory and installed with
# pacman -U from the local filesystem, which does not require a remote .sig.
set -euo pipefail

REPO="menearmenear/dcord"
ASSET="dcord-x86_64.pkg.tar.zst"
URL="https://github.com/${REPO}/releases/latest/download/${ASSET}"

if [[ "$(uname -m)" != "x86_64" ]]; then
  echo "dcord packages are currently built for x86_64 (this machine is $(uname -m))." >&2
  echo "Build from source instead: https://github.com/${REPO}" >&2
  exit 1
fi

if [[ "$(id -u)" -ne 0 ]]; then
  echo "Run this installer with sudo." >&2
  exit 1
fi

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

echo "Downloading dcord..."
curl -fL --retry 3 --progress-bar -o "$tmp/dcord.pkg.tar.zst" "$URL"

echo "Installing dcord..."
pacman -U --noconfirm "$tmp/dcord.pkg.tar.zst"

echo
echo "Installed. Run: dcord login && dcord"
