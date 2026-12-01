#!/bin/sh
# Install the Git Credential Manager fork of gh from GitHub Releases.
#
#   curl -fsSL https://github.com/kosuke9809/cli/releases/latest/download/install-gcm.sh | sh
#
# Environment variables:
#   GH_GCM_VERSION      release tag to install, e.g. v2.83.0-gcm.1 (default: latest)
#   GH_GCM_INSTALL_DIR  directory to install gh into (default: /usr/local/bin)
#   GH_GCM_REPO         repository that publishes the releases (default: kosuke9809/cli)
#   GH_GCM_BASE_URL     download directory URL, overriding GH_GCM_REPO and GH_GCM_VERSION (for example, an internal
#                       mirror holding gh_<os>_<arch>.tar.gz and checksums.txt)
#
# The archive is verified against the release's checksums.txt before installation.
set -eu

repo="${GH_GCM_REPO:-kosuke9809/cli}"
version="${GH_GCM_VERSION:-latest}"
install_dir="${GH_GCM_INSTALL_DIR:-/usr/local/bin}"

fail() {
	echo "install-gcm: $*" >&2
	exit 1
}

case "$(uname -s)" in
Linux) os=linux ;;
Darwin) os=darwin ;;
*) fail "unsupported operating system: $(uname -s)" ;;
esac

case "$(uname -m)" in
x86_64 | amd64) arch=amd64 ;;
aarch64 | arm64) arch=arm64 ;;
*) fail "unsupported architecture: $(uname -m)" ;;
esac

if [ -n "${GH_GCM_BASE_URL:-}" ]; then
	base_url="${GH_GCM_BASE_URL%/}"
elif [ "$version" = latest ]; then
	base_url="https://github.com/${repo}/releases/latest/download"
else
	base_url="https://github.com/${repo}/releases/download/${version}"
fi

download() {
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL -o "$2" "$1"
	elif command -v wget >/dev/null 2>&1; then
		wget -q -O "$2" "$1"
	else
		fail "curl or wget is required"
	fi
}

sha256() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | cut -d ' ' -f 1
	elif command -v shasum >/dev/null 2>&1; then
		shasum -a 256 "$1" | cut -d ' ' -f 1
	else
		fail "sha256sum or shasum is required to verify the download"
	fi
}

archive="gh_${os}_${arch}.tar.gz"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

echo "Downloading ${base_url}/${archive}..."
download "${base_url}/${archive}" "${tmp}/${archive}" || fail "failed to download ${base_url}/${archive}"
download "${base_url}/checksums.txt" "${tmp}/checksums.txt" || fail "failed to download ${base_url}/checksums.txt"

expected="$(awk -v f="$archive" '$2 == f { print $1 }' "${tmp}/checksums.txt")"
[ -n "$expected" ] || fail "no checksum for ${archive} in checksums.txt"
actual="$(sha256 "${tmp}/${archive}")"
[ "$expected" = "$actual" ] || fail "checksum mismatch for ${archive}: expected ${expected}, got ${actual}"

tar -xzf "${tmp}/${archive}" -C "$tmp"
mkdir -p "$install_dir" 2>/dev/null || true
[ -w "$install_dir" ] || fail "cannot write to ${install_dir}; run as root or set GH_GCM_INSTALL_DIR"
cp "${tmp}/gh_${os}_${arch}/bin/gh" "${install_dir}/gh"
chmod 755 "${install_dir}/gh"

echo "Installed $("${install_dir}/gh" --version | head -n 1) to ${install_dir}/gh"

if ! git credential-manager --version >/dev/null 2>&1; then
	echo "warning: Git Credential Manager was not found. gh needs it to authenticate." >&2
	echo "         https://github.com/git-ecosystem/git-credential-manager" >&2
fi
