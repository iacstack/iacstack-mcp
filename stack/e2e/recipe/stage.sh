#!/usr/bin/env bash
# Optional single-node integration lab. Run from stack/ after reading docs/runner-020.md.
# Does not submit runs or decisions. Caller keeps the reviewed id for scoped cleanup.
set -euo pipefail
umask 077
: "${APP:?installed Stack package}" "${CLI:?verified plugin}" "${LAB:?private lab directory}" "${id:?unique owned lab name}"
test "$(realpath -e "$LAB")" = "$LAB"
[[ -O "$LAB" && "$LAB" =~ ^/tmp/iacstack-mcp-020\.[a-zA-Z0-9]{8}$ && "$id" =~ ^iacstack-mcp-v1-020-[a-z0-9]{8}$ ]]
[[ -z "$(ls -A "$LAB")" && -x "$APP/bin/stack-console" && "$CLI" == /* ]]
export CONTEXT="kind-$id" KUBECONFIG="$LAB/kube" DOCKER_CONFIG="$LAB/docker"
export HELM_CACHE_HOME="$LAB/helm-cache" HELM_CONFIG_HOME="$LAB/helm-config" HELM_DATA_HOME="$LAB/helm-data"
mkdir "$DOCKER_CONFIG" "$LAB/store"
echo "b1fefa62b876451db951fb86e6a243cc694c6d33aa192bed608f1ba051bb0b7d  $CLI" | sha256sum --strict -c -
(cd "$APP" && sha256sum --strict -c BINARIES.sha256)
[[ "$(docker context inspect --format '{{(index .Endpoints "docker").Host}}')" == unix://* && ( -z "${DOCKER_HOST:-}" || "$DOCKER_HOST" == unix://* ) ]]
existing=$(kind get clusters)
if grep -Fxq "$id" <<<"$existing"; then exit 1; fi
for image in "$id-store:lab" "$id-terraform:recipe" "$id-opentofu:recipe"; do
  if docker image inspect "$image" >/dev/null 2>&1; then exit 1; fi
done
printf '%s' "$id" > "$LAB/owner"
ref=3234ab12ce710f58af09a306e59cb2697152bfac
url=https://raw.githubusercontent.com/iacstack/iac-stack-controller/$ref/tests/e2e
curl -fsSL --retry 3 "$url/artifacts.Dockerfile" -o "$LAB/store/Dockerfile"
curl -fsSL --retry 3 "$url/services.yaml" -o "$LAB/services.yaml"
curl -fsSL --retry 3 https://github.com/tektoncd/pipeline/releases/download/v1.18.0/release.yaml -o "$LAB/tekton.yaml"
helm pull argo-workflows --repo https://argoproj.github.io/argo-helm --version 2.0.20 --destination "$LAB"
helm pull oci://ghcr.io/iacstack/charts/iacstack-controller --version 0.8.5 --destination "$LAB" 2>&1 | tee "$LAB/chart.log"
grep -Fq 'Digest: sha256:947da99b840222c59f6d3004ccea155224d11525458e046eee670fa6af04de23' "$LAB/chart.log"
(cd "$LAB" && sha256sum --strict -c - <<'EOF'
df3d4983a9718ab439da50073069fc952ab355a753e74888b6c5137b2e22ebf5  argo-workflows-2.0.20.tgz
3fea921dc5ae4d7eab8423a89e1e75b61c7bb608c0562e295aee580221e89864  iacstack-controller-0.8.5.tgz
029c8400e42d0fcd4fc669140d382af1f1d8ae86202b710d6197ae22bd48be5f  tekton.yaml
c9c6af50f9173d3460176a2ba519366ee7f4f1acc0cb6c7665458b7328d54079  store/Dockerfile
5cb3fcefd66bc041e5a9141ffc75e65651a17776dc3d40744c15167eed3e211d  services.yaml
EOF
)
bash e2e/recipe/images.sh
docker build -t "$id-store:lab" "$LAB/store" >"$LAB/store.log" 2>&1
docker image inspect "$id-store:lab" --format '{{.Id}}' > "$LAB/store-image"
controller=ghcr.io/iacstack/iacstack-controller:v0.8.5
docker pull "$controller" | grep -F 'Digest: sha256:727441c925c7c8a6c0b2adb2643c34f81769977e02cadc29d316f88b561f92e5'
kind create cluster --name "$id" --kubeconfig "$KUBECONFIG" --image kindest/node:v1.35.0 --wait 120s
[[ "$(kubectl config current-context)" == "$CONTEXT" ]]
kubectl --context "$CONTEXT" --kubeconfig "$KUBECONFIG" apply --server-side -f "$LAB/tekton.yaml" > "$LAB/tekton-install.log"
kind load docker-image --name "$id" "$controller" "$id-store:lab"
source e2e/recipe/install.sh
for dep in tekton-pipelines-controller tekton-pipelines-webhook; do
  kc -n tekton-pipelines rollout status "deployment/$dep" --timeout=4m
done
python3 -B e2e/recipe/generate.py "$APP" "$CLI" "$LAB"
