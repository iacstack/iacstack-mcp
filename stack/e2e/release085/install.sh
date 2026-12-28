#!/usr/bin/env bash
set -euo pipefail
[[ "$CONTEXT" == kind-iacstack-mcp-v1-* && "$(kubectl config current-context)" == "$CONTEXT" ]]
kc create -f "$LAB/setup.yaml"
sed "s|REPLACE_WITH_RUNNER_IMAGE|$image|g" "$LAB/workflow.yaml" | kc create -f -
kc create namespace tekton-lab
kc -n tekton-lab create sa failure-runner
for sa in iacstack-quickstart check-readonly check-results; do
 kc -n argo-workflows create sa "$sa"
done
kc -n argo-workflows patch sa check-readonly --type merge -p '{"automountServiceAccountToken":false}'
kc -n argo-workflows create role lab-results --verb=create,patch --resource=workflowtaskresults.argoproj.io
kc -n argo-workflows create rolebinding lab-results --role=lab-results --serviceaccount=argo-workflows:iacstack-quickstart --serviceaccount=argo-workflows:check-results
kc create -f - <<'EOF'
apiVersion: v1
kind: Secret
metadata:
  name: check-results.service-account-token
  namespace: argo-workflows
  annotations: {kubernetes.io/service-account.name: check-results}
type: kubernetes.io/service-account-token
EOF
check_uid=$(kc -n argo-workflows get sa check-readonly -o jsonpath='{.metadata.uid}')
# The lab uses the upstream day-two alias and the same retry probe as the historical suite.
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
hc install iacstack-controller "$LAB/iacstack-controller-0.8.5.tgz" -n platform-system --create-namespace \
 -f "$LAB/mixed.yaml" -f "$LAB/controller-values.yaml" --set replicaCount=1 \
 --set-string "nativeWorkflows[0].check.image=$ref,nativeWorkflows[0].check.serviceAccountName=check-readonly,nativeWorkflows[0].check.serviceAccountUID=$check_uid,nativeWorkflows[0].check.executorServiceAccountName=check-results" \
 --wait --timeout 4m
kc create -f "$LAB/stack.yaml"
kc create -f "$LAB/failure.yaml"
kc create -f e2e/release085/success.yaml
kc -n day2-operations wait --for=condition=Idle iacstack/local-day2 --timeout=90s
source e2e/fixtures.sh
for ns in platform-system tekton-lab argo-workflows; do
  kc -n "$ns" create role fixture --verb=get,list --resource=iacstacks.iacstack.io,iacstackcheckrequests.iacstack.io,workflows.argoproj.io,pipelineruns.tekton.dev,taskruns.tekton.dev,pods,pods/log
  kc -n "$ns" create rolebinding fixture --role=fixture --serviceaccount=day2-operations:operator
done
kc -n platform-system create role inspect --verb=create --resource=iacstackcheckrequests.iacstack.io
kc -n platform-system create rolebinding inspect --role=inspect --serviceaccount=day2-operations:operator
export PROBE_IMAGE="$image"
source e2e/retry-fixtures.sh
kc -n platform-system wait --for=condition=Ready iacstack/public-test --timeout=120s
for ns in platform-system tekton-lab; do
  kc -n "$ns" wait --for=condition=Failed iacstack/fail-plan --timeout=120s
done
kc -n platform-system get iacstack public-test -o jsonpath='{.metadata.uid}' > "$LAB/public-uid"
kc -n platform-system get iacstack public-test -o jsonpath='{.status.capabilities.integrationHash}' > "$LAB/public-integration"
