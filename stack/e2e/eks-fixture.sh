#!/usr/bin/env bash
# Called only inside an already validated test phase on the dedicated EKS cluster.
set -euo pipefail
: "${SESSION:?}" "${KUBECONFIG:?}" "${lab:?}"
ns="mcp-$SESSION"
[[ "$ns" =~ ^mcp-[a-z0-9][a-z0-9-]{2,22}[a-z0-9]$ ]]
[[ "$(kubectl config current-context)" == "$ns" ]]
# Never adopt or modify an extant namespace. Partial setup requires review/down.
kubectl get namespaces -o json | jq -e --arg n "$ns" '[.items[].metadata.name] | index($n)==null' >/dev/null
python3 eks_fixture.py "$SESSION" namespace | kubectl create -f -
curl -fsSL --retry 3 https://github.com/argoproj/argo-helm/releases/download/argo-workflows-2.0.20/argo-workflows-2.0.20.tgz -o "$lab/argo.tgz"
echo "df3d4983a9718ab439da50073069fc952ab355a753e74888b6c5137b2e22ebf5  $lab/argo.tgz" | sha256sum -c -
helm --kubeconfig "$KUBECONFIG" install mcp-argo "$lab/argo.tgz" -n "$ns" --set server.enabled=false --wait --timeout 5m
helm --kubeconfig "$KUBECONFIG" pull oci://ghcr.io/iacstack/charts/iacstack-controller --version 0.5.0 --destination "$lab" 2>&1 | tee "$lab/chart.log"
grep -Fq 'Digest: sha256:2efacf12becb21fa56917b9993ed7462dc01453c881211bd3ef8eba0bdd4ff7d' "$lab/chart.log"
python3 eks_fixture.py "$SESSION" values > "$lab/values.json"
helm --kubeconfig "$KUBECONFIG" install mcp-controller "$lab/iacstack-controller-0.5.0.tgz" -n "$ns" -f "$lab/values.json" --wait --timeout 5m
python3 eks_fixture.py "$SESSION" resources | kubectl create -f -
python3 eks_fixture.py "$SESSION" stack | kubectl create -f -
kubectl -n "$ns" wait --for=condition=Idle iacstack/local-probe --timeout=90s
echo "Fixture ready: local-probe, fixed request mcp-probe. Separately review/sign its harmless no-op request before test."
