#!/usr/bin/env bash
# Sourced by kind.sh only inside a new isolated Kind cluster.
set -euo pipefail
[[ "$CONTEXT" == kind-iacstack-mcp-v1-* && "$(kubectl config current-context)" == "$CONTEXT" ]]
rev=3234ab12ce710f58af09a306e59cb2697152bfac
runner=ghcr.io/iacstack/iacstack-runner-opentofu:v0.8.5
controller=ghcr.io/iacstack/iacstack-controller:v0.8.5
hc pull oci://ghcr.io/iacstack/charts/iacstack-controller --version 0.8.5 --destination "$LAB" 2>&1 | tee "$LAB/chart.log"
grep -Fq 'Digest: sha256:947da99b840222c59f6d3004ccea155224d11525458e046eee670fa6af04de23' "$LAB/chart.log"
hc pull argo-workflows --repo https://argoproj.github.io/argo-helm --version 2.0.20 --destination "$LAB"
curl -fsSL --retry 3 https://github.com/tektoncd/pipeline/releases/download/v1.18.0/release.yaml -o "$LAB/tekton.yaml"
for f in examples/day2-ondemand/{setup,workflow,stack,controller-values} tests/e2e/adoption/{failure,mixed}; do
  curl -fsSL --retry 3 "https://raw.githubusercontent.com/iacstack/iac-stack-controller/$rev/$f.yaml" -o "$LAB/${f##*/}.yaml"
done
(cd "$LAB"; sha256sum -c - <<'EOF'
df3d4983a9718ab439da50073069fc952ab355a753e74888b6c5137b2e22ebf5  argo-workflows-2.0.20.tgz
3fea921dc5ae4d7eab8423a89e1e75b61c7bb608c0562e295aee580221e89864  iacstack-controller-0.8.5.tgz
029c8400e42d0fcd4fc669140d382af1f1d8ae86202b710d6197ae22bd48be5f  tekton.yaml
4d56b6e718c1029f43bbc037b648c98c4b483fe45833becba71075127bf30f88  stack.yaml
4cbe4a88802dd5aae4694b0e6754d0570bb10bd68054574d03763988c89ab4e2  workflow.yaml
83b00b35b412ce64882054e900bc255517b91d774d07c9dfe001b12da0204f46  setup.yaml
84ca0952082d4c5f3fe57934ea5617c3f39d564793e6806504b03633060d0620  controller-values.yaml
991ecd147bc1348aee7cae30432ce7ed823b3143e5e117e876ff686ddf18526b  mixed.yaml
7975eafb9a5137842513aab22c498a2d95a2b6fbb54b9741dda47b28b9b3308c  failure.yaml
EOF
)
hc install argo-workflows "$LAB/argo-workflows-2.0.20.tgz" -n argo-workflows --create-namespace --set server.enabled=false --wait --timeout 5m
kc apply --server-side -f "$LAB/tekton.yaml" > "$LAB/tekton-install"
for dep in tekton-pipelines-controller tekton-pipelines-webhook; do
 kc -n tekton-pipelines rollout status "deployment/$dep" --timeout=4m
done
docker pull "$runner" | grep -F 'Digest: sha256:f4659b9658e9df58b333130a25ef4a8676ebf6aa68c7784d295dec7c3d95c031'
docker pull "$controller" | grep -F 'Digest: sha256:727441c925c7c8a6c0b2adb2643c34f81769977e02cadc29d316f88b561f92e5'
docker run --rm --network none --entrypoint cat "$runner" /usr/local/bin/iacstack > "$LAB/bin/iacstack"
chmod 700 "$LAB/bin/iacstack"
cp "$(command -v kubectl)" "$LAB/image/kubectl"
cp e2e/release085/check.sh "$LAB/image/iacstack-check"
printf 'FROM %s\nCOPY --chmod=0755 kubectl /usr/local/bin/kubectl\nCOPY --chmod=0555 iacstack-check /iacstack-check\n' "$runner" > "$LAB/image/Dockerfile"
if docker image inspect "$image" >/dev/null 2>&1; then exit 1; fi
built=true
docker build -q -t "$image" "$LAB/image"
kind load docker-image --name "$id" "$image" "$runner" "$controller"
node="$id-control-plane"
digest=$(docker exec "$node" ctr -n k8s.io images ls | awk -v tag="docker.io/library/$image" '$1==tag{print $3}')
[[ "$digest" =~ ^sha256:[a-f0-9]{64}$ ]]
ref="docker.io/library/$id@$digest"
docker exec "$node" ctr -n k8s.io images tag "docker.io/library/$image" "$ref" || docker exec "$node" crictl inspecti "$ref" >/dev/null
printf '%s' "${digest#sha256:}" > "$LAB/check-runner"
