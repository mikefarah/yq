#!/bin/sh
set -ex

# retry <tool> <command...>: downloads sometimes fail, so try a few times.
# set -e doesn't apply to a function run this way, so chain its commands with &&
retry() {
  tool=$1
  shift
  attempt=1
  until "$@"; do
    if [ "${attempt}" -ge 4 ]; then
      echo "Error: could not install ${tool} after ${attempt} attempts" >&2
      exit 1
    fi
    echo "Installing ${tool} failed, trying again" >&2
    sleep $((attempt * 5))
    attempt=$((attempt + 1))
  done
}

# run_installer <url> <args...>: not "curl | sh", which hides a failed download
run_installer() {
  curl -sSfL "$1" -o "${DEVTOOLS_TMPDIR}/install.sh" && shift && sh "${DEVTOOLS_TMPDIR}/install.sh" "$@"
}

DEVTOOLS_TMPDIR=$(mktemp -d)
trap 'rm -rf "${DEVTOOLS_TMPDIR}"' EXIT

retry golang.org/x/tools go mod download golang.org/x/tools@v0.44.0
retry golangci-lint run_installer https://raw.githubusercontent.com/golangci/golangci-lint/27774aaf853a4fd21f1dd5e69439459dc1b26e68/install.sh -b "$(go env GOPATH)/bin" v2.13.2
retry gosec run_installer https://raw.githubusercontent.com/securego/gosec/5eb1d104ef85ff2c905c877eb600e8c1dee33a22/install.sh v2.30.0

TYPOS_VERSION=v1.47.2
TYPOS_OS=$(uname -s | tr '[:upper:]' '[:lower:]')
TYPOS_ARCH=$(uname -m)
case "${TYPOS_ARCH}" in
  x86_64) TYPOS_ARCH=x86_64 ;;
  aarch64|arm64) TYPOS_ARCH=aarch64 ;;
  *)
    echo "unsupported architecture for typos: ${TYPOS_ARCH}"
    exit 1
    ;;
esac
case "${TYPOS_OS}" in
  linux) TYPOS_TARGET="${TYPOS_ARCH}-unknown-linux-musl" ;;
  darwin) TYPOS_TARGET="${TYPOS_ARCH}-apple-darwin" ;;
  *)
    echo "unsupported OS for typos: ${TYPOS_OS}"
    exit 1
    ;;
esac
TYPOS_ARCHIVE="typos-${TYPOS_VERSION}-${TYPOS_TARGET}.tar.gz"
TYPOS_URL="https://github.com/crate-ci/typos/releases/download/${TYPOS_VERSION}/${TYPOS_ARCHIVE}"
case "${TYPOS_TARGET}" in
  aarch64-apple-darwin) TYPOS_SHA256=23ca24a9186b5cb395b5f6c8eea8cdb02911c8980833e016454b56e90c3bd474 ;;
  aarch64-unknown-linux-musl) TYPOS_SHA256=596d5c6b9ecf34307f68bea649178c5b45a4398fe3a1fcef9598e85aa2ccb742 ;;
  x86_64-apple-darwin) TYPOS_SHA256=469a2d9fc894b0cdcec6e4fa3719b4c4638e195feee6517d4845450f8e8985c6 ;;
  x86_64-unknown-linux-musl) TYPOS_SHA256=7aef58932fc123b4cf4b40d86468e89a3297d80169051d7cfd13a235e05fc426 ;;
  *)
    echo "unsupported typos target: ${TYPOS_TARGET}"
    exit 1
    ;;
esac
download_typos() {
  curl -sSfL "${TYPOS_URL}" -o "${DEVTOOLS_TMPDIR}/${TYPOS_ARCHIVE}" || return 1
  TYPOS_ACTUAL_SHA256=$(sha256sum "${DEVTOOLS_TMPDIR}/${TYPOS_ARCHIVE}" 2>/dev/null | cut -d' ' -f1)
  if [ -z "${TYPOS_ACTUAL_SHA256}" ]; then
    TYPOS_ACTUAL_SHA256=$(shasum -a 256 "${DEVTOOLS_TMPDIR}/${TYPOS_ARCHIVE}" | cut -d' ' -f1)
  fi
  if [ "${TYPOS_ACTUAL_SHA256}" != "${TYPOS_SHA256}" ]; then
    echo "typos archive checksum mismatch: expected ${TYPOS_SHA256}, got ${TYPOS_ACTUAL_SHA256}"
    return 1
  fi
}
retry typos download_typos
tar xzf "${DEVTOOLS_TMPDIR}/${TYPOS_ARCHIVE}" -C "${DEVTOOLS_TMPDIR}"
install -m 755 "${DEVTOOLS_TMPDIR}/typos" "$(go env GOPATH)/bin/typos"
