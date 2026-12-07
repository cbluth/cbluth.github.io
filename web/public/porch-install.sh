#!/bin/sh
# Installs porch, the site in one program, from its GitHub releases:
#
#   curl -fsSL https://cobin.io/porch-install.sh | sh
#
# PORCH_VERSION=v0.1.0 picks a release (default: the latest). PORCH_DIR picks the folder
# (default: ~/.local/bin, or /usr/local/bin as root). PORCH_DOWNLOAD is another place with
# the release's files (a mirror). Linux and macOS, amd64 and arm64.
# The download is checked against the release's SHA256SUMS.

set -eu

REPO=cbluth/cbluth.github.io

fail() {
	echo "porch install: $*" >&2
	exit 1
}

fetch() { # URL FILE
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL "$1" -o "$2"
	elif command -v wget >/dev/null 2>&1; then
		wget -qO "$2" "$1"
	else
		fail "needs curl or wget"
	fi
}

sha256() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | cut -d' ' -f1
	else
		shasum -a 256 "$1" | cut -d' ' -f1
	fi
}

main() {
	case $(uname -s) in
	Linux) os=linux ;;
	Darwin) os=darwin ;;
	*) fail "no build for $(uname -s): build it from source (make build)" ;;
	esac
	case $(uname -m) in
	x86_64 | amd64) arch=amd64 ;;
	aarch64 | arm64) arch=arm64 ;;
	*) fail "no build for $(uname -m): build it from source (make build)" ;;
	esac

	version=${PORCH_VERSION:-latest}
	if [ -n "${PORCH_DOWNLOAD:-}" ]; then
		base=$PORCH_DOWNLOAD
	elif [ "$version" = latest ]; then
		base=https://github.com/$REPO/releases/latest/download
	else
		base=https://github.com/$REPO/releases/download/$version
	fi
	if [ -n "${PORCH_DIR:-}" ]; then
		dir=$PORCH_DIR
	elif [ "$(id -u)" = 0 ]; then
		dir=/usr/local/bin
	else
		dir=$HOME/.local/bin
	fi

	name=porch-$os-$arch.gz
	tmp=$(mktemp -d)
	trap 'rm -rf "$tmp"' EXIT
	echo "downloading porch ($version, $os/$arch)"
	fetch "$base/$name" "$tmp/$name" || fail "couldn't download $base/$name"
	fetch "$base/SHA256SUMS" "$tmp/SHA256SUMS" || fail "couldn't download $base/SHA256SUMS"
	want=$(awk -v f="$name" '$2 == f { print $1 }' "$tmp/SHA256SUMS")
	[ -n "$want" ] || fail "$name isn't in SHA256SUMS"
	[ "$(sha256 "$tmp/$name")" = "$want" ] || fail "$name doesn't match its SHA256SUMS: not installed"

	gunzip "$tmp/$name"
	chmod 755 "$tmp/porch-$os-$arch"
	mkdir -p "$dir"
	mv "$tmp/porch-$os-$arch" "$dir/porch"
	echo "installed $dir/porch ($("$dir/porch" version))"

	case ":$PATH:" in
	*":$dir:"*) run=porch ;;
	*)
		run=$dir/porch
		echo "note: $dir isn't on your PATH; add it, or run $dir/porch"
		;;
	esac
	echo
	echo "start your site:  $run run"
}

main "$@" # all of the script has arrived before anything runs
