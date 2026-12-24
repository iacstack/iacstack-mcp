#!/usr/bin/env bash
# Manually authorized isolated EKS session. No application/provider credentials in MCP.
set -euo pipefail
umask 077
cd "$(dirname "$0")"
: "${ACTION:?}" "${SESSION:?}" "${SANDBOX_ACCOUNT:?}" "${SANDBOX_REGION:?}" "${AUTHORIZED_SESSION:?}"
[[ "$SESSION" == "$AUTHORIZED_SESSION" && "$SESSION" =~ ^[a-z0-9][a-z0-9-]{2,22}[a-z0-9]$ ]]
[[ "$SANDBOX_ACCOUNT" =~ ^[0-9]{12}$ && "$SANDBOX_REGION" =~ ^[a-z]{2}-[a-z]+-[0-9]$ ]]
[[ "$ACTION" == up || "$ACTION" == test || "$ACTION" == down ]]
[[ "$(aws sts get-caller-identity --query Account --output text)" == "$SANDBOX_ACCOUNT" ]]
export AWS_REGION="$SANDBOX_REGION" AWS_DEFAULT_REGION="$SANDBOX_REGION"
name="mcp-$SESSION"
base=$PWD
lab=$(mktemp -d "$base/.eks-lab.XXXXXXXX")
trap '[[ "$lab" == "$base"/.eks-lab.???????? && ! -L "$lab" ]] && rm -rf -- "$lab"' EXIT
export KUBECONFIG="$lab/admin.kube"
check() { python3 eks-session.py "$1" "$SESSION" "$SANDBOX_ACCOUNT" "$SANDBOX_REGION"; }
owned_stacks() {
  aws cloudformation list-stacks --output json > "$lab/stacks.json"
  jq -r --arg prefix "eksctl-$name-" '.StackSummaries[] | select(.StackStatus != "DELETE_COMPLETE" and (.StackName | startswith($prefix))) | .StackName' "$lab/stacks.json" > "$lab/names"
  mapfile -t names < "$lab/names"
  printf '[]\n' > "$lab/owned.json"
  for stack in "${names[@]}"; do
    aws cloudformation describe-stacks --stack-name "$stack" --query Stacks --output json > "$lab/one.json"
    jq -s 'add' "$lab/owned.json" "$lab/one.json" > "$lab/merged.json"
    mv "$lab/merged.json" "$lab/owned.json"
  done
  check stacks < "$lab/owned.json" >/dev/null
}
verify_cluster() {
  aws eks describe-cluster --name "$name" --query cluster --output json > "$lab/cluster.json"
  check "$1" < "$lab/cluster.json" >/dev/null
}
# Capture listing separately so errors do not become absent in a conditional.
aws eks list-clusters --output json > "$lab/clusters.json"
jq -e '.clusters | type == "array"' "$lab/clusters.json" >/dev/null
exists=false
if jq -e --arg name "$name" '.clusters | index($name) != null' "$lab/clusters.json" >/dev/null; then exists=true; fi
owned_stacks
case "$ACTION" in
  up)
    [[ "$exists" == false && "$(jq length "$lab/owned.json")" == 0 ]]
    : "${PRIVATE_SUBNETS_JSON:?}" "${EXPIRES_AT:?}"
    python3 eks-session.py config "$SESSION" "$SANDBOX_ACCOUNT" "$SANDBOX_REGION" --expires "$EXPIRES_AT" <<<"$PRIVATE_SUBNETS_JSON" > "$lab/cluster-config.json"
    # Tags and expected resource names persist even if provisioning only partially succeeds.
    echo "Creating authorized session $name; expiry $EXPIRES_AT. If interrupted, run down for this session."
    eksctl create cluster -f "$lab/cluster-config.json" --kubeconfig "$KUBECONFIG"
    verify_cluster test
    owned_stacks
    ;;
  test)
    [[ "$exists" == true ]]
    verify_cluster test
    # Admin kubeconfig exists only for setup. It is deliberately not given to the MCP.
    aws eks update-kubeconfig --name "$name" --kubeconfig "$KUBECONFIG" --alias "$name" >/dev/null
    namespace="mcp-$SESSION"
    if [[ "${PREPARE_FIXTURE:-false}" == true ]]; then
      export lab
      bash eks-fixture.sh
      echo "FIXTURE_READY: execution receipt not yet qualified"
      exit 0
    fi
    # Operator-prepared harmless fixture and explicit receipt. Never create or mutate desired state.
    if [[ -z "${FIXTURE_STACK:-}" || -z "${RECEIPT_NAME:-}" || -z "${RECEIPT_UID:-}" ]]; then
      echo "BLOCKED: prepare the pinned controller fixture and independently signed successful request first" >&2
      exit 2
    fi
    [[ "$FIXTURE_STACK" == local-probe && "$RECEIPT_NAME" == mcp-probe && "$RECEIPT_UID" =~ ^[a-f0-9-]{36}$ ]]
    kubectl get namespace "$namespace" -o json | jq -e --arg s "$SESSION" '.metadata.labels["iacstack.io/mcp-session"] == $s' >/dev/null
    # Confirm the installed released image and fixture digest before making a qualification claim.
    kubectl -n "$namespace" get deploy -l app.kubernetes.io/instance=mcp-controller -o json |
      jq -e '[.items[].spec.template.spec.containers[] | select(.name=="controller") | .image] == ["ghcr.io/iacstack/iacstack-controller@sha256:aa233d5644b4127e0ab9e7256a67f01981cb21dcbf05fcb8734086350be1f84e"]' >/dev/null
    kubectl -n "$namespace" get workflowtemplate local-probe -o json |
      jq -e '[.spec.templates[] | select(.script) | .script.image] | length==2 and all(.=="ghcr.io/iacstack/iacstack-runner-opentofu@sha256:f59b964617e1a3fa7fab1f2b8647963e02306befbf624f54847bc8cfaf8543a5")' >/dev/null
    # A pre-provisioned reader SA with named read only is required; no broad role or grant created here.
    kubectl -n "$namespace" create token mcp-reader --duration=10m > "$lab/token"
    token=$(cat "$lab/token"); echo "::add-mask::$token"
    jq --arg ns "$namespace" --rawfile token "$lab/token" '{
      apiVersion:"v1",kind:"Config",clusters:[{name:"lab",cluster:{server:.endpoint,"certificate-authority-data":.certificateAuthority.data}}],
      contexts:[{name:"lab",context:{cluster:"lab",user:"reader",namespace:$ns}}],
      "current-context":"lab",users:[{name:"reader",user:{token:($token|rtrimstr("\n"))}}]}' "$lab/cluster.json" > "$lab/reader.kube"
    unset token
    reader_uid=$(kubectl -n "$namespace" get sa mcp-reader -o jsonpath='{.metadata.uid}')
    [[ -n "$reader_uid" ]]
    kubectl --kubeconfig "$lab/reader.kube" auth whoami -o json | jq -e --arg ns "$namespace" --arg uid "$reader_uid" '.status.userInfo.username == ("system:serviceaccount:"+$ns+":mcp-reader") and .status.userInfo.uid==$uid' >/dev/null
    set +e
    denied=$(kubectl --kubeconfig "$lab/reader.kube" auth can-i create iacstackrunrequests.iacstack.io -n "$namespace")
    code=$?
    set -e
    [[ "$code" == 1 && "$denied" == no ]]
    jq -n --arg ns "$namespace" --arg c "$name" '{cluster:$c,context:"lab",namespace:$ns}' > "$lab/profile.json"
    cd ..
    go build -mod=readonly -trimpath -o "$lab/server" ./cmd/iacstack-mcp
    go build -mod=readonly -trimpath -o "$lab/client" ./examples/client
    # Closed read-only profile. A separately authorized signed operation must already exist.
    jq -nc --arg stack "$FIXTURE_STACK" --arg r "$RECEIPT_NAME" --arg uid "$RECEIPT_UID" '
      {name:"capabilities",arguments:{}},
      {name:"get_stack_status",arguments:{name:$stack}},
      {name:"get_operation_result",arguments:{kind:"run",name:$r,uid:$uid}},
      {name:"list_stacks",arguments:{}}' |
      env -i LANG=C "$lab/client" -server "$lab/server" -config "$lab/profile.json" -kubeconfig "$lab/reader.kube" > "$lab/replies.jsonl"
    jq -se --arg uid "$RECEIPT_UID" 'length==4 and .[0].data.operationsConfigured==false and .[0].data.manualRetry=="Unsupported"
      and .[1].data.uid!=null and .[2].data.request.uid==$uid and .[2].data.request.stack.uid==.[1].data.uid and .[2].data.terminalObserved==true and .[2].data.state=="Succeeded"
      and (.[3]|type=="array") and (.[3]|tostring|contains("Forbidden"))' "$lab/replies.jsonl" >/dev/null
    echo "PASS: private endpoint, SA identity, read/deny, signed-request receipt observation. Expiry/revocation and original signing remain separate manual evidence."
    cd e2e
    ;;
  down)
    if "$exists"; then verify_cluster cluster; fi
    # Exact tags, names and account verified before any deletion; partial setup is handled without assuming an active cluster.
    if "$exists" || [[ "$(jq length "$lab/owned.json")" != 0 ]]; then
      eksctl delete cluster --name "$name" --region "$SANDBOX_REGION" --wait
    fi
    aws eks list-clusters --output json > "$lab/clusters.json"
    jq -e --arg name "$name" '.clusters | index($name) == null' "$lab/clusters.json" >/dev/null
    owned_stacks
    [[ "$(jq length "$lab/owned.json")" == 0 ]]
    echo "Scoped cluster and CloudFormation stacks absent; operator must also review tagged residual volumes/network resources."
    ;;
esac
