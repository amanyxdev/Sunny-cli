#!/bin/sh
set -eu

case "$(uname -s)" in
    Linux) os=linux ;;
    Darwin) os=darwin ;;
    *) echo "Sunny supports Linux and macOS." >&2; exit 1 ;;
esac
case "$(uname -m)" in
    x86_64|amd64) arch=amd64 ;;
    aarch64|arm64) arch=arm64 ;;
    *) echo "Sunny supports AMD64 and ARM64." >&2; exit 1 ;;
esac

for command in curl mktemp chmod mv; do
    if ! command -v "$command" >/dev/null 2>&1; then
        echo "Sunny installation requires $command." >&2
        exit 1
    fi
done

install_dir=${SUNNY_INSTALL_DIR:-"$HOME/.local/bin"}
mkdir -p "$install_dir"
work_dir=$(mktemp -d "$install_dir/.sunny-install.XXXXXX")
trap 'rm -rf "$work_dir"' EXIT
trap 'exit 1' HUP INT TERM

asset="sunny-$os-$arch"
url="https://github.com/amanyxdev/Sunny-cli/releases/latest/download/$asset"
echo "Downloading Sunny..."
curl -fsSL --retry 3 "$url" -o "$work_dir/$asset"
curl -fsSL --retry 3 "$url.sha256" -o "$work_dir/$asset.sha256"

if command -v sha256sum >/dev/null 2>&1; then
    actual=$(sha256sum "$work_dir/$asset")
elif command -v shasum >/dev/null 2>&1; then
    actual=$(shasum -a 256 "$work_dir/$asset")
else
    echo "Sunny installation requires sha256sum or shasum." >&2
    exit 1
fi
read -r expected remainder < "$work_dir/$asset.sha256"
if [ "${actual%% *}" != "$expected" ]; then
    echo "Sunny release failed checksum verification." >&2
    exit 1
fi
if [ -d "$install_dir/sunny" ]; then
    echo "Sunny installation path is a directory: $install_dir/sunny" >&2
    exit 1
fi
chmod 755 "$work_dir/$asset"
mv -f "$work_dir/$asset" "$install_dir/sunny"

echo "Sunny installed to $install_dir/sunny"
case ":$PATH:" in
    *":$install_dir:"*) echo "Run sunny to get started." ;;
    *)
        echo "Add $install_dir to your PATH, then run sunny."
        echo "For sh, bash or zsh, run:"
        printf '  export PATH="%s:$PATH"\n' "$install_dir"
        ;;
esac
