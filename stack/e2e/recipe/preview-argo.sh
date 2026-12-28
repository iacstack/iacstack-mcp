#!/usr/bin/env bash
# Pin the disposable Argo server leaf over an authenticated local Kind tunnel.
set -euo pipefail
umask 077
[[ "$CONTEXT" == "kind-$id" && "$id" =~ ^iacstack-mcp-v1-020-[a-z0-9]{8}$ && "$(kubectl --kubeconfig "$LAB/kube" config current-context)" == "$CONTEXT" ]]
kc() { kubectl --context "$CONTEXT" --kubeconfig "$LAB/kube" "$@"; }
export KUBECONFIG="$LAB/kube"
kubectl --context "$CONTEXT" --kubeconfig "$LAB/kube" -n argo-workflows port-forward --address 127.0.0.1 service/argo-workflows-server :2746 > "$LAB/port.log" 2>&1 &
forward=$!
trap 'kill "$forward" >/dev/null 2>&1 || true; wait "$forward" 2>/dev/null || true' EXIT
for i in {1..25}; do if grep -q 'Forwarding from' "$LAB/port.log";then break;fi;sleep 0.25;done
port=$(sed -n 's/.*127.0.0.1:\([0-9]*\) .*/\1/p' "$LAB/port.log"|head -1)
[[ "$port" =~ ^[0-9]+$ ]]
if [[ ! -e "$LAB/argo-leaf.crt" ]]; then
  openssl s_client -connect "127.0.0.1:$port" -servername localhost </dev/null 2>/dev/null | openssl x509 -out "$LAB/argo-leaf.crt"
fi
openssl verify -verify_hostname localhost -CAfile "$LAB/argo-leaf.crt" "$LAB/argo-leaf.crt" >&2
export CURL_CA_BUNDLE="$LAB/argo-leaf.crt" IACSTACK_ARGO_URL="https://localhost:$port"
IACSTACK_ARGO_TOKEN=$(kc -n argo-workflows create token reviewer --duration=10m)
export IACSTACK_ARGO_TOKEN
"$CLI" plan review-argo -n platform-system
