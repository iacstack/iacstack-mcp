#!/usr/bin/env bash
# Source after fixtures.sh on the candidate Kind lab only. The harness
# creates the original intent and fault. MCP only submits RetryRequests.
set -euo pipefail
[[ "$CONTEXT" == kind-iacstack-mcp-v1-* && "$(kubectl config current-context)" == "$CONTEXT" ]]
: "${PROBE_IMAGE:?}"
k create namespace retry-lab
k -n retry-lab create serviceaccount probe
k -n retry-lab create role probe --verb=create,patch --resource=workflowtaskresults.argoproj.io
k -n retry-lab create rolebinding probe --role=probe --serviceaccount=retry-lab:probe
k -n retry-lab create role observe --verb=get --resource=iacstacks.iacstack.io,iacstackretryrequests.iacstack.io,iacstackrunrequests.iacstack.io,workflows.argoproj.io
k -n retry-lab create rolebinding observe --role=observe --serviceaccount=day2-operations:operator --serviceaccount=day2-operations:reader
k -n retry-lab create role retry --verb=create --resource=iacstackretryrequests.iacstack.io
k -n retry-lab create rolebinding retry --role=retry --serviceaccount=day2-operations:operator
k -n day2-operations get sa reader -o jsonpath='{.metadata.uid}' > "$LAB/reader-uid"
sed "s|PROBE_IMAGE|$PROBE_IMAGE|g" <<'EOF' | k create -f -
apiVersion: argoproj.io/v1alpha1
kind: WorkflowTemplate
metadata: {name: retry-probe, namespace: retry-lab}
spec:
  entrypoint: exercise
  serviceAccountName: probe
  activeDeadlineSeconds: 240
  arguments:
    parameters: [{name: intent}]
  templates:
  - name: exercise
    steps:
    - - {name: resolve, template: resolve}
    - - {name: fault, template: fault}
    - - {name: finish, template: finish}
  - name: resolve
    outputs:
      parameters:
      - name: execution-binding
        globalName: execution-binding
        valueFrom: {path: /tmp/resolved-source}
    container:
      image: PROBE_IMAGE
      imagePullPolicy: Never
      command: [iacstack]
      args: [resolve, --reference, probe-v1, --binding, lab-only]
      env:
      - {name: INTENT, value: "{{workflow.parameters.intent}}"}
      - {name: WORKFLOW, value: "{{workflow.name}}"}
  - name: fault
    container:
      image: PROBE_IMAGE
      imagePullPolicy: Never
      command: [bash, -ec]
      args: ['jq -e ''.pinnedReference == "probe-v1" and .binding == "lab-only"'' <<< "$INTENT" >/dev/null']
      env:
      - {name: INTENT, value: "{{workflow.parameters.intent}}"}
  - name: finish
    outputs:
      parameters:
      - name: execution-result
        globalName: execution-result
        valueFrom: {path: /tmp/execution-result}
    container:
      image: PROBE_IMAGE
      imagePullPolicy: Never
      command: [iacstack]
      args: [result, --outcome, NoChanges]
      env:
      - {name: INTENT, value: "{{workflow.parameters.intent}}"}
      - {name: WORKFLOW, value: "{{workflow.name}}"}
EOF
for n in continuous individual; do
 mode=Continuous
 if [[ "$n" == individual ]];then mode=OnDemand;fi
 k create -f - <<EOF
apiVersion: iacstack.io/v1alpha1
kind: IaCStack
metadata:
  name: $n
  namespace: retry-lab
  annotations: {iacstack.io/revision: "probe-v1"}
spec:
  workflowRef: {name: retry-probe}
  sourceRef: {repository: local, path: probe, version: probe-v1}
  reconciliation: {mode: $mode, retryPolicy: {strategy: None}}
  inputs: {id: base}
  allowedOverrides: {id: {enum: [base, frozen]}}
EOF
 k -n retry-lab get iacstack "$n" -o jsonpath='{.metadata.uid}' > "$LAB/$n-uid"
done
"$LAB/bin/iacstack" kubectl run individual --name original --input id=frozen -n retry-lab
for n in continuous individual;do
 k -n retry-lab wait --for=jsonpath='{.status.execution.retryEligible}'=true "iacstack/$n" --timeout=125s
done
