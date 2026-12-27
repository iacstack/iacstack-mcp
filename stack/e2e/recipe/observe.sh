#!/usr/bin/env bash
# Local-only readback via the installed SDK client, with a separate read identity.
set -euo pipefail
umask 077
[[ "$CONTEXT" == "kind-$id" && "$id" =~ ^iacstack-mcp-v1-020-[a-z0-9]{8}$ && "$(kubectl --kubeconfig "$LAB/kube" config current-context)" == "$CONTEXT" ]]
kc() { kubectl --context "$CONTEXT" --kubeconfig "$LAB/kube" "$@"; }
viewer=$(mktemp -d "$LAB/viewer.XXXXXXXX")
trap 'rm -f -- "$viewer/reader" "$viewer/profile"; rmdir -- "$viewer"' EXIT
server=$(kc config view --minify -o jsonpath='{.clusters[0].cluster.server}')
[[ "$server" == https://127.0.0.1:* ]]
ca=$(kc config view --minify --raw -o jsonpath='{.clusters[0].cluster.certificate-authority-data}')
for engine in argo tekton;do
  ns=argo-workflows; stacks=platform-system
  if [[ "$engine" == tekton ]];then ns=tekton-lab;stacks=tekton-lab;fi
  cat > "$viewer/reader" <<EOF
apiVersion: v1
kind: Config
clusters:
- name: lab
  cluster: {server: "$server", certificate-authority-data: "$ca"}
contexts:
- name: lab
  context: {cluster: lab, user: reader, namespace: $stacks}
current-context: lab
users:
- name: reader
  user: {token: "$(kc -n "$ns" create token viewer --duration=10m)"}
EOF
  printf '{"controllerVersion":"v0.8.5","context":"lab","cluster":"lab","namespace":"%s","workflowNamespace":"%s"}\n' "$stacks" "$ns" > "$viewer/profile"
  uid=$(kc -n "$stacks" get iacstackrunrequest "manual-$engine" -o jsonpath='{.metadata.uid}')
  "$APP/bin/stack-console" -server "$APP/bin/iacstack-mcp" -config "$viewer/profile" -kubeconfig "$viewer/reader" 2>"$LAB/$engine.discovery" > "$LAB/$engine.readback" <<EOF
{"name":"capabilities","arguments":{}}
{"name":"get_stack_status","arguments":{"name":"review-$engine"}}
{"name":"get_operation_result","arguments":{"kind":"run","name":"manual-$engine","uid":"$uid"}}
EOF
  if grep -qE '^(prepare_operation|request_)' "$LAB/$engine.discovery";then exit 1;fi
  jq -sce --arg engine "$engine" --arg uid "$uid" '
    select(length==3 and .[0].data.operationsConfigured==false and .[1].data.execution.engine==$engine
      and .[2].data.request.uid==$uid and .[2].data.request.stack.uid==.[1].data.uid) |
    {engine:$engine,phase:.[1].data.execution.phase,approval:.[1].data.execution.approvalState,closure:.[1].data.execution.closure,
     request:.[2].data.state,reason:.[2].data.request.reason,terminal:.[2].data.terminalObserved}' "$LAB/$engine.readback"
done
