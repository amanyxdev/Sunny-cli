#!/bin/sh
set -eu

case "$(uname -s)" in
    Linux|Darwin) ;;
    *) echo "Sunny supports Linux and macOS." >&2; exit 1 ;;
esac

for command in curl go tar mktemp install; do
    if ! command -v "$command" >/dev/null 2>&1; then
        echo "Sunny installation requires $command (Go 1.24 or later)." >&2
        exit 1
    fi
done

install_dir=${SUNNY_INSTALL_DIR:-"$HOME/.local/bin"}
work_dir=$(mktemp -d)
trap 'rm -rf "$work_dir"' EXIT
trap 'exit 1' HUP INT TERM

echo "Downloading Sunny..."
curl -fsSL --retry 3 https://github.com/amanyxdev/Sunny-cli/archive/refs/heads/main.tar.gz -o "$work_dir/source.tar.gz"
mkdir "$work_dir/source"
tar -xzf "$work_dir/source.tar.gz" -C "$work_dir/source" --strip-components=1

echo "Building Sunny..."
(
    cd "$work_dir/source"
    go build -buildvcs=false -o "$work_dir/sunny" ./cmd/sunny
)

mkdir -p "$install_dir"
install -m 755 "$work_dir/sunny" "$install_dir/sunny"

echo "Sunny installed to $install_dir/sunny"
case ":$PATH:" in
    *":$install_dir:"*) echo "Run sunny to get started." ;;
    *)
        echo "Add $install_dir to your PATH, then run sunny."
        echo "For sh, bash or zsh, run:"
        printf '  export PATH="%s:$PATH"\n' "$install_dir"
        ;;
esac
