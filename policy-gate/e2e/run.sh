#!/usr/bin/env bash
# Linux amd64 only. Run from a separate checkout. No cloud identity required.
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."
[[ "$(uname -sm)" == "Linux x86_64" ]]
unset GATE_TEST_RELEASE GATE_TEST_SOURCE_MAP GATE_TEST_OFFICIAL_CONTRACT
checksum_hash=c37546b8d41b799d4bd63c1c0b62c452780d00edc69921da7917d1337f37681a
archive_hash=bb05d164aa0ddba10ca87cf606fa5820ba69314e0a216da09549b2464de84a1b
binary_hash=459d3e3cd6030c8a0128a9340ce07e3ff7049c8dea3a9f1bbd92361c1ff7ebe2
case "${1:-source}" in
  source) sha=726ca866471a3e96a9ed761049dcb647236ac850 ;;
  source-map) sha=23f70942a70ddffe8d48e02349fe9e92c943894d; export GATE_TEST_SOURCE_MAP=1 ;;
  official) sha=8f089017af714b4181af9b10e01b05e517fa3ba3
    export GATE_TEST_RELEASE=v1.2.1 ;;
  official-source-map)
    # No synthetic substitute: the reviewed manifest is required and the
    # exact official Gate binary must support the future release pin.
    upstream=$(python3 -B ../scripts/gate_release_guard.py manifest release-upstream.json)
    sha=$(jq -er .commit <<<"$upstream")
    export GATE_TEST_OFFICIAL_CONTRACT="$sha" GATE_TEST_SOURCE_MAP=1
    export GATE_TEST_RELEASE=$(jq -er .tag <<<"$upstream")
    checksum_hash=$(jq -er .checksumsSha256 <<<"$upstream")
    archive_hash=$(jq -er .archiveSha256 <<<"$upstream")
    binary_hash=$(jq -er .binarySha256 <<<"$upstream")
    ;;
  *) exit 2 ;;
esac
lab=$(mktemp -d /tmp/gate-mcp-test.XXXXXXXX)
cleanup() {
  if [[ "$lab" == /tmp/gate-mcp-test.???????? && ! -L "$lab" ]]; then
    rm -rf -- "$lab"
  fi
}
trap cleanup EXIT
export GOMAXPROCS=3
mkdir "$lab/bin" "$lab/out" "$lab/home"
if [[ -n "${GATE_SOURCE:-}" ]]; then
  # Use a pre-verified source archive during local development only.
  [[ "$GATE_SOURCE" = /* && "${GATE_SOURCE_SHA:-}" == "$sha" ]]
  sourceDir="$GATE_SOURCE"
else
  sourceDir="$lab/gate"
  mkdir "$sourceDir"
  curl -4fsSL --retry 3 "https://codeload.github.com/iacstack/iac-policy-gate/tar.gz/$sha" |
    tar xz -C "$sourceDir" --strip-components=1
fi
echo "Testing IaC Policy Gate CLI from $sha"
if [[ -n "${GATE_TEST_RELEASE:-}" ]]; then
  (
    cd "$lab"
    base="https://github.com/iacstack/iac-policy-gate/releases/download/$GATE_TEST_RELEASE"
    asset="iac-policy-gate_${GATE_TEST_RELEASE}_linux_amd64.tar.gz"
    curl -4fsSL --retry 3 "$base/SHA256SUMS" -o SHA256SUMS
    echo "$checksum_hash  SHA256SUMS" | sha256sum -c -
    curl -4fsSL --retry 3 "$base/$asset" -o "$asset"
    grep -Fx "$archive_hash  $asset" SHA256SUMS | sha256sum -c -
    tar xzf "$asset" iac-policy-gate
    echo "$binary_hash  iac-policy-gate" | sha256sum -c -
    cp iac-policy-gate bin/gate
  )
else
  (cd "$sourceDir" && CGO_ENABLED=0 go build -mod=readonly -trimpath -o "$lab/bin/gate" ./cmd/iac-policy-gate)
fi
if [[ -n "${GATE_PACKAGE_SERVER:-}" ]]; then
  [[ "$GATE_PACKAGE_SERVER" = /* && -f "$GATE_PACKAGE_SERVER" && ! -L "$GATE_PACKAGE_SERVER" && -x "$GATE_PACKAGE_SERVER" ]]
  cp "$GATE_PACKAGE_SERVER" "$lab/bin/server"
else
  CGO_ENABLED=0 go build -mod=readonly -buildvcs=false -trimpath -o "$lab/bin/server" ./cmd/iac-policy-gate-mcp
fi
if [[ -n "${GATE_PACKAGE_CONSOLE:-}" ]]; then
  [[ "$GATE_PACKAGE_CONSOLE" = /* && -f "$GATE_PACKAGE_CONSOLE" && ! -L "$GATE_PACKAGE_CONSOLE" && -x "$GATE_PACKAGE_CONSOLE" ]]
fi
sha256sum "$lab/bin/gate" "$lab/bin/server" | cut -d' ' -f1

# These are the only plans created by the harness. No backend, apply,
# remote module or external provider. The server never runs these tools.
for engine in terraform tofu; do
  mkdir "$lab/$engine"
  (
    cd "$lab/$engine"
    tool=$(command -v "$engine")
    tf() { env -i HOME="$lab/home" PATH=/usr/bin:/bin CHECKPOINT_DISABLE=1 TF_IN_AUTOMATION=1 "$tool" "$@"; }
    tf version | head -1
    cat > main.tf <<'EOF'
variable "value" {
  type = string
}
resource "terraform_data" "local" {
  input = var.value
}
EOF
    tf init -input=false -backend=false -no-color >/dev/null
    for value in dev offlist; do
      tf plan -refresh=false -input=false -lock=false -no-color -var "value=$value" -out=saved >/dev/null
      tf show -json saved > "$lab/$engine-$value.json"
    done
  )
done
export GATE_TEST_LAB="$lab" GATE_TEST_ROOT="$sourceDir"
go test -mod=readonly -v -count=1 -timeout=4m ./e2e
schema="$lab/schema.json"
curl -4fsSL --retry 3 https://raw.githubusercontent.com/oasis-tcs/sarif-spec/main/sarif-2.1/schema/sarif-schema-2.1.0.json -o "$schema"
echo "c3b4bb2d6093897483348925aaa73af03b3e3f4bd4ca38cef26dcb4212a2682e  $schema" | sha256sum -c -
python3 - "$schema" "$lab/out" <<'PY'
import json, jsonschema, sys
from pathlib import Path
files = list(Path(sys.argv[2]).glob("*.sarif"))
assert files
schema = json.loads(Path(sys.argv[1]).read_text())
for f in files:
    jsonschema.validate(json.loads(f.read_text()), schema)
print("OASIS SARIF 2.1.0 validated", len(files))
PY
