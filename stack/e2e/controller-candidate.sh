#!/usr/bin/env bash
# Called by kind.sh only in the explicit candidate lane. All builds are local.
set -euo pipefail
sha=af0d649836f501a9d2e931a20eec309da84dc689
[[ "$CONTEXT" == kind-iacstack-mcp-v1-* && "$(kubectl config current-context)" == "$CONTEXT" ]]
echo "Controller and CLI source $sha"
mkdir -p "$LAB/core" "$LAB/manager"
curl -4fsSL --retry 3 "https://codeload.github.com/iacstack/iac-stack-controller/tar.gz/$sha" |
  tar -xz --strip-components=1 -C "$LAB/core" --wildcards '*/go.mod' '*/go.sum' '*/api/*' '*/cmd/*' '*/internal/*' '*/charts/*'
(
  cd "$LAB/core"
  export CGO_ENABLED=0 GOMAXPROCS=3
  go build -mod=readonly -o "$LAB/manager/manager" ./cmd
  go build -mod=readonly -o "$LAB/bin/iacstack" ./cmd/iacstack
)
chmod 755 "$LAB/manager/manager"
printf 'FROM scratch\nCOPY manager /manager\nUSER 65532\nENTRYPOINT ["/manager"]\n' > "$LAB/manager/Dockerfile"
controller="$id:manager"
if docker image inspect "$controller" >/dev/null 2>&1; then exit 1; fi
docker info >/dev/null
managerBuilt=true
docker build -q -t "$controller" "$LAB/manager"
cp "$LAB/bin/iacstack" "$LAB/image/iacstack"
chmod 755 "$LAB/image/iacstack"
printf 'FROM %s\nCOPY --chmod=0755 kubectl iacstack /usr/local/bin/\n' "$runner" > "$LAB/image/Dockerfile"
cat >> "$LAB/controller-values.yaml" <<'EOF'
- name: retry-probe
  namespaceMode: stack
  templateRef: {name: retry-probe}
  serviceAccountName: probe
  contract: {authorization: true}
  parameters:
    input: {intent: intent}
    output:
      executionBinding: execution-binding
      authorizationRequest: authorization-request
      executionResult: execution-result
defaultWorkflow: local-day2
EOF
chart="$LAB/core/charts/iacstack-controller"
settings=(--set image.repository="$id" --set-string image.tag=manager --set replicaCount=1)
