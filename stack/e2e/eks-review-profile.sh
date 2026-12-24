#!/usr/bin/env bash
# Operator-only bootstrap; not invoked by CI or the MCP. Key remains on independent reviewer.
set -euo pipefail
umask 077
cd "$(dirname "$0")"
: "${SESSION:?}" "${SANDBOX_ACCOUNT:?}" "${SANDBOX_REGION:?}" "${AUTHORIZED_SESSION:?}" "${REVIEWER_PUBLIC_KEY:?}" "${PROFILE_DIR:?}"
[[ "$SESSION" == "$AUTHORIZED_SESSION" && "$SESSION" =~ ^[a-z0-9][a-z0-9-]{2,22}[a-z0-9]$ ]]
[[ "$PROFILE_DIR" = /* && -d "$PROFILE_DIR" && ! -L "$PROFILE_DIR" ]]
[[ "$(stat -c %a "$PROFILE_DIR")" == 700 && "$(stat -c %u "$PROFILE_DIR")" == "$(id -u)" ]]
[[ "$SANDBOX_ACCOUNT" =~ ^[0-9]{12}$ && "$(aws sts get-caller-identity --query Account --output text)" == "$SANDBOX_ACCOUNT" ]]
export AWS_REGION="$SANDBOX_REGION" AWS_DEFAULT_REGION="$SANDBOX_REGION"
ns="mcp-$SESSION"
tmp=$(mktemp -d "$PROFILE_DIR/.review.XXXXXXXX")
trap '[[ "$tmp" == "$PROFILE_DIR"/.review.???????? && ! -L "$tmp" ]] && rm -rf -- "$tmp"' EXIT
export KUBECONFIG="$tmp/admin.kube"
aws eks describe-cluster --name "$ns" --query cluster --output json > "$tmp/cluster.json"
python3 eks-session.py test "$SESSION" "$SANDBOX_ACCOUNT" "$SANDBOX_REGION" < "$tmp/cluster.json" >/dev/null
aws eks update-kubeconfig --name "$ns" --kubeconfig "$KUBECONFIG" --alias "$ns" >/dev/null
kubectl get namespace "$ns" -o json | jq -e --arg s "$SESSION" '.metadata.labels["iacstack.io/mcp-session"]==$s' >/dev/null
uid=$(kubectl -n "$ns" get sa mcp-operator -o jsonpath='{.metadata.uid}')
[[ -n "$uid" ]]
kubectl -n "$ns" get iacstack local-probe -o json > "$tmp/stack.json"
jq -e '.spec.reconciliation.mode=="OnDemand" and .spec.inputs=={operation:"verify"} and .spec.allowedOverrides=={operation:{enum:["verify"]}} and .spec.sourceRef=={repository:"local-probe",path:"checked-probe",version:"v1"}' "$tmp/stack.json" >/dev/null
kubectl -n "$ns" create token mcp-operator --duration=10m > "$tmp/token"
jq --arg ns "$ns" --rawfile token "$tmp/token" '{
  apiVersion:"v1",kind:"Config",clusters:[{name:"lab",cluster:{server:.endpoint,"certificate-authority-data":.certificateAuthority.data}}],
  contexts:[{name:"lab",context:{cluster:"lab",user:"operator",namespace:$ns}}],
  "current-context":"lab",users:[{name:"operator",user:{token:($token|rtrimstr("\n"))}}]}' "$tmp/cluster.json" > "$tmp/operator.kube"
kubectl --kubeconfig "$tmp/operator.kube" auth whoami -o json | jq -e --arg uid "$uid" --arg ns "$ns" '.status.userInfo.uid==$uid and .status.userInfo.username==("system:serviceaccount:"+$ns+":mcp-operator")' >/dev/null
[[ "$(kubectl --kubeconfig "$tmp/operator.kube" auth can-i create iacstackrunrequests.iacstack.io -n "$ns")" == yes ]]
if [[ ! -e "$PROFILE_DIR/ledger" ]]; then mkdir -m 700 "$PROFILE_DIR/ledger"; fi
[[ -d "$PROFILE_DIR/ledger" && ! -L "$PROFILE_DIR/ledger" && "$(stat -c %a "$PROFILE_DIR/ledger")" == 700 ]]
jq --arg ns "$ns" --arg uid "$uid" --arg pub "$REVIEWER_PUBLIC_KEY" --arg ledger "$PROFILE_DIR/ledger" '{
  cluster:$ns,context:"lab",namespace:$ns,operations:{client:"stack-console",clientVersion:"1",
  ledger:$ledger,reviewerPublicKey:$pub,username:("system:serviceaccount:"+$ns+":mcp-operator"),userUID:$uid,
  targets:{"local-probe":{uid:.metadata.uid,generation:.metadata.generation,revision:(.metadata.annotations["iacstack.io/revision"]//""),
    reconcile:false,run:true,retry:false,impact:"Read-only isolated local-probe verification; no provider or infrastructure changes.",
    overrides:{operation:["verify"]}}}}}' "$tmp/stack.json" > "$tmp/operator.json"
for file in operator.json operator.kube; do
  [[ ! -L "$PROFILE_DIR/$file" ]]
  mv "$tmp/$file" "$PROFILE_DIR/$file"
done
echo "Static operator profile refreshed; private ledger retained. Keep reviewer key off this host. Review the existing mcp-probe request before any submission."
