#!/bin/sh
# Installs todomux, for Linux and macOS on amd64 and arm64:
#
#   curl -fsSL https://raw.githubusercontent.com/dsrosen6/todomux/main/install.sh | sh
#
# It downloads the latest release from GitHub, checks it against the release's
# checksums, and puts todomux in ~/.local/bin, in place of one that is there.
# Two environment variables, given to sh, change that:
#
#   TODOMUX_INSTALL_DIR  the directory to put it in
#   TODOMUX_VERSION      the release to install, such as v0.3.0
set -eu

releases=https://github.com/dsrosen6/todomux/releases

fail() {
	printf 'install.sh: %s\n' "$*" >&2
	exit 1
}

has() { command -v "$1" >/dev/null 2>&1; }

# The files being made, for clean to remove however the script ends.
tmp='' new=''
clean() {
	[ -z "$tmp" ] || rm -rf "$tmp"
	[ -z "$new" ] || rm -f "$new"
}

# download URL FILE
download() {
	curl -fsSL -o "$2" "$1" || fail "couldn't download $1, so nothing was installed"
}

# sha256 FILE prints its SHA-256.
sha256() {
	if has sha256sum; then
		sha256sum <"$1"
	else
		shasum -a 256 <"$1"
	fi | cut -d ' ' -f 1
}

# Everything is in a function that the last line calls, so that a script cut
# short on its way into sh does nothing.
main() {
	case $(uname -s) in
	Linux) os=linux ;;
	Darwin) os=darwin ;;
	*) fail "todomux has no build for $(uname -s), so nothing was installed" ;;
	esac
	case $(uname -m) in
	x86_64 | amd64) arch=amd64 ;;
	aarch64 | arm64) arch=arm64 ;;
	*) fail "todomux has no build for $(uname -s) on $(uname -m), so nothing was installed" ;;
	esac
	for tool in curl tar gzip mktemp; do
		has "$tool" || fail "it needs $tool, which isn't on the PATH"
	done
	has sha256sum || has shasum || fail "it needs sha256sum or shasum to check the download, and neither is on the PATH"

	version=${TODOMUX_VERSION:-latest}
	case $version in
	latest) from=$releases/latest/download ;;
	v*) from=$releases/download/$version ;;
	*) from=$releases/download/v$version ;;
	esac
	dir=${TODOMUX_INSTALL_DIR:-${HOME:?}/.local/bin}
	archive=todomux_${os}_${arch}.tar.gz

	trap clean EXIT
	trap 'exit 1' HUP INT TERM
	tmp=$(mktemp -d)

	download "$from/checksums.txt" "$tmp/checksums.txt"
	want=$(awk -v name="$archive" '$2 == name { print $1 }' "$tmp/checksums.txt")
	[ -n "$want" ] || fail "that release has no $archive, so nothing was installed"
	download "$from/$archive" "$tmp/$archive"
	[ "$(sha256 "$tmp/$archive")" = "$want" ] ||
		fail "the downloaded $archive doesn't match the release's checksum, so nothing was installed"
	tar -xzf "$tmp/$archive" -C "$tmp" todomux

	mkdir -p "$dir" || fail "couldn't make $dir: set TODOMUX_INSTALL_DIR to another directory"
	dir=$(cd "$dir" && pwd)
	[ ! -d "$dir/todomux" ] || fail "$dir/todomux is a directory: set TODOMUX_INSTALL_DIR to another one"
	# Beside the old file and then in its place, never written into it, as a
	# running todomux has that open.
	new=$(mktemp "$dir/.todomux-install-XXXXXX") ||
		fail "couldn't write to $dir: set TODOMUX_INSTALL_DIR to another directory"
	cat "$tmp/todomux" >"$new"
	chmod 755 "$new"
	installed=$("$new" version) || fail "the downloaded todomux doesn't run here, so nothing was installed"
	mv -f "$new" "$dir/todomux"
	new=''
	printf 'Installed %s in %s.\n' "$installed" "$dir"

	case :$PATH: in
	*":$dir:"*)
		found=$(command -v todomux || true)
		[ "$found" = "$dir/todomux" ] ||
			printf '\nThe todomux your shell runs is another one, %s, which comes first on your PATH.\n' "$found"
		;;
	*)
		# shellcheck disable=SC2016 # $PATH is for the reader's shell
		printf '\n%s is not on your PATH. Add this line to the file your shell reads at the start\n(such as ~/.bashrc or ~/.zshrc), and open a new terminal:\n\n  export PATH="%s:$PATH"\n' "$dir" "$dir"
		;;
	esac
}

main
