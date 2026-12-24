#!/usr/bin/env bash
# Test only locally built artifacts or verified downloads from the same workflow.
set -euo pipefail
umask 077
dist=$(realpath "$1")
cd "$(dirname "$0")/.."
version=$(bash scripts/version.sh print)
python3 -B scripts/release_guard.py archives "$dist" "$version"
lab=$(mktemp -d /tmp/mcp-smoke.XXXXXXXX)
cleanup() {
  if [[ "$lab" == /tmp/mcp-smoke.???????? && ! -L "$lab" ]]; then rm -rf -- "$lab"; fi
}
trap cleanup EXIT
(
  cd "$dist"
  sha256sum --strict -c SHA256SUMS
  [[ $(wc -l < SHA256SUMS) == 2 ]]
  for name in iacstack-mcp iac-policy-gate-mcp; do
    base="${name}_v${version}_linux_amd64"
    grep -Fx "$(sha256sum "$base.tar.gz")" SHA256SUMS
    tar xzf "$base.tar.gz" -C "$lab"
    (cd "$lab/$base" && test -s LICENSE && test -s THIRD_PARTY_NOTICES.txt && sha256sum --strict -c BINARIES.sha256)
  done
)
for build in "$lab"/*/BUILD; do grep -Fx "commit=$(git rev-parse HEAD)" "$build"; grep -Fx "version=v$version" "$build"; done
if [[ $# == 1 ]]; then
  sha=8f089017af714b4181af9b10e01b05e517fa3ba3
  (
    cd "$lab"
    mkdir source
    base=https://github.com/iacstack/iac-policy-gate/releases/download/v1.2.1
    asset=iac-policy-gate_v1.2.1_linux_amd64.tar.gz
    curl -4fsSL --retry 3 "$base/SHA256SUMS" -o SHA256SUMS
    echo 'c37546b8d41b799d4bd63c1c0b62c452780d00edc69921da7917d1337f37681a  SHA256SUMS' | sha256sum -c -
    curl -4fsSL --retry 3 "$base/$asset" -o "$asset"
    grep -Fx "bb05d164aa0ddba10ca87cf606fa5820ba69314e0a216da09549b2464de84a1b  $asset" SHA256SUMS | sha256sum -c -
    tar xzf "$asset" iac-policy-gate
    curl -4fsSL --retry 3 "https://codeload.github.com/iacstack/iac-policy-gate/tar.gz/$sha" |
      tar xz -C source --strip-components=1
  )
  set -- "$dist" "$lab/iac-policy-gate" "$lab/source"
fi
[[ $# == 3 && "$2" = /* && "$3" = /* ]]
timeout 100s python3 -I scripts/smoke.py "$lab" "$2" "$3" "$version"
