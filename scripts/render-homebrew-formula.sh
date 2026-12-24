#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -ne 2 ]; then
  echo "Usage: $0 <tag> <checksums-file>" >&2
  exit 1
fi

TAG="$1"
CHECKSUMS_FILE="$2"

if [[ ! "$TAG" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "error: tag must match vX.Y.Z (got: $TAG)" >&2
  exit 1
fi

if [ ! -r "$CHECKSUMS_FILE" ]; then
  echo "error: checksums file not readable: $CHECKSUMS_FILE" >&2
  exit 1
fi

VERSION="${TAG#v}"

sha_for() {
  local target="$1"
  local archive="kubew_${TAG}_${target}.tar.gz"
  local sha
  sha="$(awk -v file="$archive" '$2 == file { print $1; exit }' "$CHECKSUMS_FILE")"
  if [[ ! "$sha" =~ ^[0-9a-f]{64}$ ]]; then
    echo "error: missing or invalid sha256 for ${archive} in ${CHECKSUMS_FILE}" >&2
    exit 1
  fi
  printf '%s' "$sha"
}

SHA_DARWIN_ARM64="$(sha_for darwin_arm64)"
SHA_DARWIN_AMD64="$(sha_for darwin_amd64)"
SHA_LINUX_ARM64="$(sha_for linux_arm64)"
SHA_LINUX_AMD64="$(sha_for linux_amd64)"

cat <<EOF
class Kubew < Formula
  desc "Terminal pane showing which versions your Kubernetes deployments run"
  homepage "https://github.com/gcg/kubew"
  version "${VERSION}"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/gcg/kubew/releases/download/${TAG}/kubew_${TAG}_darwin_arm64.tar.gz"
      sha256 "${SHA_DARWIN_ARM64}"
    else
      url "https://github.com/gcg/kubew/releases/download/${TAG}/kubew_${TAG}_darwin_amd64.tar.gz"
      sha256 "${SHA_DARWIN_AMD64}"
    end
  end

  on_linux do
    if Hardware::CPU.arm? && Hardware::CPU.is_64_bit?
      url "https://github.com/gcg/kubew/releases/download/${TAG}/kubew_${TAG}_linux_arm64.tar.gz"
      sha256 "${SHA_LINUX_ARM64}"
    else
      url "https://github.com/gcg/kubew/releases/download/${TAG}/kubew_${TAG}_linux_amd64.tar.gz"
      sha256 "${SHA_LINUX_AMD64}"
    end
  end

  def install
    bin.install "kubew"
  end

  test do
    assert_match "v#{version}", shell_output("#{bin}/kubew --version")
  end
end
EOF
