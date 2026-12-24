#!/usr/bin/env bash
# Linux amd64 only. Run from a separate checkout. No cloud identity required.
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."
[[ "$(uname -sm)" == "Linux x86_64" ]]
sha=726ca866471a3e96a9ed761049dcb647236ac850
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
(cd "$sourceDir" && CGO_ENABLED=0 go build -mod=readonly -trimpath -o "$lab/bin/gate" ./cmd/iac-policy-gate)
CGO_ENABLED=0 go build -mod=readonly -trimpath -o "$lab/bin/server" ./cmd/iac-policy-gate-mcp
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
