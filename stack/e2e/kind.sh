#!/usr/bin/env bash
# Standalone qualification on a new Linux amd64 Kind cluster. No existing
# kubeconfig, release, global Docker configuration or cloud account is used.
set -euo pipefail
umask 077
case "${1:-released}" in
  released|candidate|release085) lane="${1:-released}" ;;
  candidate-day2) lane=candidate ;;
  *) exit 2 ;;
esac
unset STACK_MCP_RETRY_KIND STACK_MCP_085
cd "$(dirname "$0")/.."
[[ "$(uname -sm)" == "Linux x86_64" ]]
for bin in go kind kubectl helm docker curl sha256sum; do command -v "$bin" >/dev/null; done
[[ "$(docker context inspect --format '{{(index .Endpoints "docker").Host}}')" == unix://* ]]
[[ -z "${DOCKER_HOST:-}" || "$DOCKER_HOST" == unix://* ]]
export LAB
LAB=$(mktemp -d "$PWD/.kind-lab.XXXXXXXX")
id="iacstack-mcp-v1-$(basename "$LAB" | cut -d. -f3 | tr '[:upper:]' '[:lower:]')"
export CONTEXT="kind-$id" KUBECONFIG="$LAB/kube"
image="$id:day2"
created=false
built=false
managerBuilt=false
source e2e/cleanup.sh
trap cleanup_kind_lab EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
mkdir "$LAB/bin" "$LAB/image"
CGO_ENABLED=0 go build -mod=readonly -buildvcs=false -trimpath -o "$LAB/bin/" ./cmd/...
(cd "$LAB/bin" && sha256sum iacstack-mcp iacstack-confirm)
existing=$(kind get clusters)
if grep -Fxq "$id" <<<"$existing"; then exit 1; fi
# A failed create can still leave resources owned by this fresh name.
created=true
kind create cluster --name "$id" --kubeconfig "$KUBECONFIG" --image kindest/node:v1.35.0 --wait 120s
[[ "$(kubectl config current-context)" == "$CONTEXT" ]]
hc() { helm --kube-context "$CONTEXT" --kubeconfig "$KUBECONFIG" "$@"; }
kc() { kubectl --context "$CONTEXT" --kubeconfig "$KUBECONFIG" "$@"; }
if [[ "$lane" == release085 ]]; then
  source e2e/release085/bootstrap.sh
  source e2e/release085/install.sh
  bash e2e/plugin085.sh "$LAB/plugin"
  CGO_ENABLED=0 go build -mod=readonly -buildvcs=false -trimpath -o "$LAB/bin/console" ./examples/client
  python3 -B e2e/offline085.py "$LAB/bin/iacstack-mcp" "$LAB/bin/console" "$LAB/plugin/kubectl-iacstack" "$KUBECONFIG" "$CONTEXT"
  STACK_MCP_KIND="$LAB" STACK_MCP_RETRY_KIND="$LAB" STACK_MCP_085="$LAB" go test -v -count=1 -timeout=22m -run '^Test(Kind|RetryKind|Release085)$' ./e2e
  exit 0
fi
hc install argo-workflows argo-workflows --repo https://argoproj.github.io/argo-helm \
  --version 2.0.20 -n argo-workflows --create-namespace --set server.enabled=false --wait --timeout 5m
if [[ "$lane" == released ]]; then
hc pull oci://ghcr.io/iacstack/charts/iacstack-controller --version 0.5.0 \
  --destination "$LAB" 2>&1 | tee "$LAB/chart.log"
grep -Fq 'Digest: sha256:2efacf12becb21fa56917b9993ed7462dc01453c881211bd3ef8eba0bdd4ff7d' "$LAB/chart.log"
fi
base=https://raw.githubusercontent.com/iacstack/iac-stack-controller/441065d5efef9e6b9236f6c97954dec6258b4d0a/examples/day2-ondemand
for f in setup workflow stack controller-values; do
  curl -fsSL --retry 3 "$base/$f.yaml" -o "$LAB/$f.yaml"
done
(cd "$LAB" && sha256sum -c - <<'EOF'
4d56b6e718c1029f43bbc037b648c98c4b483fe45833becba71075127bf30f88  stack.yaml
4cbe4a88802dd5aae4694b0e6754d0570bb10bd68054574d03763988c89ab4e2  workflow.yaml
83b00b35b412ce64882054e900bc255517b91d774d07c9dfe001b12da0204f46  setup.yaml
84ca0952082d4c5f3fe57934ea5617c3f39d564793e6806504b03633060d0620  controller-values.yaml
EOF
)
runner=ghcr.io/iacstack/iacstack-runner-opentofu:v0.5.0
controller=ghcr.io/iacstack/iacstack-controller:v0.5.0
docker pull "$runner" | grep -F 'Digest: sha256:f59b964617e1a3fa7fab1f2b8647963e02306befbf624f54847bc8cfaf8543a5'
cp "$(command -v kubectl)" "$LAB/image/kubectl"
chmod 755 "$LAB/image/kubectl"
if [[ "$lane" == candidate ]];then
  source e2e/controller-candidate.sh
else
chart="$LAB/iacstack-controller-0.5.0.tgz"
settings=()
docker pull "$controller" | grep -F 'Digest: sha256:aa233d5644b4127e0ab9e7256a67f01981cb21dcbf05fcb8734086350be1f84e'
docker run --rm --network none --entrypoint cat "$runner" /usr/local/bin/iacstack > "$LAB/bin/iacstack"
chmod 700 "$LAB/bin/iacstack"
printf 'FROM %s\nCOPY --chmod=0755 kubectl /usr/local/bin/kubectl\n' "$runner" > "$LAB/image/Dockerfile"
fi
if docker image inspect "$image" >/dev/null 2>&1; then exit 1; fi
docker info >/dev/null
built=true
docker build -q -t "$image" "$LAB/image"
docker run --rm --network none --user 10001 --entrypoint /bin/bash "$image" -ec 'iacstack kubectl run --help >/dev/null && kubectl version --client=true'
kind load docker-image --name "$id" "$image" "$controller"
kc create -f "$LAB/setup.yaml"
sed "s|REPLACE_WITH_RUNNER_IMAGE|$image|g" "$LAB/workflow.yaml" | kc create -f -
hc install iacstack-controller "$chart" "${settings[@]}" -n platform-system \
  --create-namespace -f "$LAB/controller-values.yaml" --wait --timeout 4m
kc create -f "$LAB/stack.yaml"
kc -n day2-operations wait --for=condition=Idle iacstack/local-day2 --timeout=90s
source e2e/fixtures.sh
selected='^TestKind$'
if [[ "$lane" == candidate ]]; then
  # TestKind checks an unpinned profile on the candidate. Only the released
  # API is tested with a deliberate pin to verify the missing resource.
  export STACK_MCP_RETRY_KIND="$LAB"
  if [[ "${1:-}" == candidate ]]; then
    export PROBE_IMAGE="$image"
    source e2e/retry-fixtures.sh
    selected='^Test(Kind|RetryKind)$'
  fi
fi
STACK_MCP_KIND="$LAB" go test -v -count=1 -timeout=18m -run "$selected" ./e2e
