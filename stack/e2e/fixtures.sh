#!/usr/bin/env bash
# Sourced only against a fresh test cluster by kind.sh.
set -euo pipefail
: "${KUBECONFIG:?}" "${LAB:?}" "${CONTEXT:?}"
[[ "$(kubectl --kubeconfig "$KUBECONFIG" config current-context)" == "$CONTEXT" ]]
[[ "$CONTEXT" == kind-iacstack-mcp-v1-* ]]
k() { kubectl --kubeconfig "$KUBECONFIG" --context "$CONTEXT" "$@"; }
team=day2-operations
stack_uid=$(k -n "$team" get iacstack local-day2 -o jsonpath='{.metadata.uid}')
k create -f - <<EOF
apiVersion: iacstack.io/v1alpha1
kind: IaCStackReconcileRequest
metadata: {name: local-day2, namespace: $team}
spec: {stackUID: "$stack_uid", sequence: 0}
EOF
k create namespace graph
for n in network ec2 ansible; do
  case "$n" in
    network) deps='suspend: true' ;;
    ec2) deps='dependsOn: [{name: network}]' ;;
    ansible) deps='dependsOn: [{name: ec2}]' ;;
  esac
  k create -f - <<EOF
apiVersion: iacstack.io/v1alpha1
kind: IaCStack
metadata: {name: $n, namespace: graph}
spec:
  sourceRef: {repository: local-day2, path: enrolled-configmaps, version: local-day2-v1}
  workflowRef: {name: local-day2}
  $deps
EOF
done
# Never pass the admin kubeconfig to the MCP process.
for sa in operator reader; do
 k -n "$team" create serviceaccount "$sa"
 k -n "$team" create role "$sa-read" --verb=get,list --resource=iacstacks.iacstack.io,iacstackrunrequests.iacstack.io,workflows.argoproj.io,pods
 k -n "$team" create rolebinding "$sa-read" --role="$sa-read" --serviceaccount="$team:$sa"
 k -n "$team" create role "$sa-slot" --verb=get --resource=iacstackreconcilerequests.iacstack.io --resource-name=local-day2
 k -n "$team" create rolebinding "$sa-slot" --role="$sa-slot" --serviceaccount="$team:$sa"
 k -n "$team" create token "$sa" --duration=1h > "$LAB/$sa.token"
 k config view --minify --raw -o jsonpath='{.clusters[0].cluster.certificate-authority-data}' > "$LAB/ca"
 server=$(k config view --minify -o jsonpath='{.clusters[0].cluster.server}')
 [[ "$server" == https://127.0.0.1:* ]]
 cat > "$LAB/$sa.kube" <<EOF
apiVersion: v1
kind: Config
clusters:
- name: lab
  cluster: {server: "$server", certificate-authority-data: "$(cat "$LAB/ca")"}
contexts:
- name: lab
  context: {cluster: lab, user: $sa, namespace: $team}
current-context: lab
users:
- name: $sa
  user: {token: "$(cat "$LAB/$sa.token")"}
EOF
done
k -n graph create role partial --verb=get --resource=iacstacks.iacstack.io --resource-name=ansible --resource-name=ec2
k -n graph create role full --verb=get,list --resource=iacstacks.iacstack.io
k -n graph create rolebinding partial --role=partial --serviceaccount="$team:reader"
k -n graph create rolebinding full --role=full --serviceaccount="$team:operator"
k -n "$team" create role log --verb=get --resource=pods/log
k -n "$team" create role trigger --verb=patch --resource=iacstackreconcilerequests.iacstack.io --resource-name=local-day2
k -n "$team" create role events --verb=create --resource=iacstackrunrequests.iacstack.io
for role in log trigger events; do
 k -n "$team" create rolebinding "$role" --role="$role" --serviceaccount="$team:operator"
done
k -n "$team" get sa operator -o jsonpath='{.metadata.uid}' > "$LAB/uid"
echo -n "$stack_uid" > "$LAB/stack-uid"
k -n graph wait --for=condition=ReconcilePending iacstack/ansible --timeout=45s
