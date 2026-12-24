"""Deterministic harmless released-Controller fixture. No AWS or provider calls."""
import json
import re
import sys

RUNNER = "ghcr.io/iacstack/iacstack-runner-opentofu@sha256:f59b964617e1a3fa7fab1f2b8647963e02306befbf624f54847bc8cfaf8543a5"
CONTROLLER_DIGEST = "sha256:aa233d5644b4127e0ab9e7256a67f01981cb21dcbf05fcb8734086350be1f84e"
STACK = "local-probe"
REQUEST = "mcp-probe"

def fixture(session, part):
    if not re.fullmatch(r"[a-z0-9][a-z0-9-]{2,22}[a-z0-9]", session):
        raise ValueError("invalid session")
    ns = "mcp-" + session
    def obj(kind, name, body, version="v1"):
        return {"kind":kind,"apiVersion":version,"metadata":{"name":name,"namespace":ns},**body}
    if part == "namespace":
        return {"kind":"Namespace","apiVersion":"v1","metadata":{"name":ns,"labels":{"iacstack.io/mcp-session":session}}}
    if part == "values":
        return {"replicaCount":1,"image":{"tag":"v0.5.0","digest":CONTROLLER_DIGEST},
                "controller":{"watchAllNamespaces":False,"stackNamespace":ns},
                "workflows":[{"name":STACK,"namespace":ns,"templateRef":{"name":STACK},
                "serviceAccountName":"mcp-runner","contract":{"authorization":True},
                "parameters":{"input":{"intent":"intent"},"output":{"executionBinding":"execution-binding",
                "authorizationRequest":"authorization-request","executionResult":"execution-result"}}}]}
    if part == "stack":
        return obj("IaCStack", STACK, {"spec":{"workflowRef":{"name":STACK},
                    "sourceRef":{"repository":"local-probe","path":"checked-probe","version":"v1"},
                    "reconciliation":{"mode":"OnDemand"},"lifecycle":{"deletionPolicy":"Retain"},
                    "inputs":{"operation":"verify"},"allowedOverrides":{"operation":{"enum":["verify"]}}}},
                    "iacstack.io/v1alpha1")
    items = []
    def rbac(name, rules):
        items.extend([obj("ServiceAccount",name,{}),obj("Role",name,{"rules":rules},"rbac.authorization.k8s.io/v1"),
                      obj("RoleBinding",name,{"subjects":[{"kind":"ServiceAccount","name":name,"namespace":ns}],
                        "roleRef":{"kind":"Role","name":name,"apiGroup":"rbac.authorization.k8s.io"}},"rbac.authorization.k8s.io/v1")])
    shared = [{"apiGroups":["iacstack.io"],"resources":["iacstacks"],"resourceNames":[STACK],"verbs":["get"]},
              {"apiGroups":["iacstack.io"],"resources":["iacstackrunrequests"],"resourceNames":[REQUEST],"verbs":["get"]}]
    rbac("mcp-reader",shared)
    rbac("mcp-operator",shared+[{"apiGroups":["iacstack.io"],"resources":["iacstackrunrequests"],"verbs":["create"]}])
    rbac("mcp-runner",[shared[0],{"apiGroups":["argoproj.io"],"resources":["workflowtaskresults"],"verbs":["create","patch"]}])
    # No cloud, provider, kubectl, state or mutation. This exercises a genuinely
    # executed, verified no-op and contract evidence, not a business approval.
    validate = """set -euo pipefail
iacstack intent read > /tmp/request.json
jq -e '.intent.operation == "apply" and .intent.deleting == false and
  .intent.sourceRef == {repository:"local-probe",path:"checked-probe",version:"v1"} and
  .intent.inputs == {operation:"verify"}' /tmp/request.json >/dev/null
"""
    def step(name, source, output):
        return {"name":name,"outputs":{"parameters":[{"name":output,"globalName":output,
                "valueFrom":{"path":"/tmp/resolved-source" if output=="execution-binding" else "/tmp/execution-result"}}]},
                "script":{"image":RUNNER,"command":["bash"],"env":[{"name":"INTENT","value":"{{workflow.parameters.intent}}"},
                          {"name":"WORKFLOW","value":"{{workflow.name}}"}],"source":source}}
    items.append(obj("WorkflowTemplate", STACK, {"spec":{"entrypoint":"run","serviceAccountName":"mcp-runner",
        "activeDeadlineSeconds":180,"securityContext":{"runAsNonRoot":True,"runAsUser":10001,"runAsGroup":10001,"fsGroup":10001},
        "arguments":{"parameters":[{"name":"intent"}]},
        "templates":[{"name":"run","steps":[[{"name":"prepare","template":"prepare"}],[{"name":"verify","template":"verify"}]]},
            step("prepare",validate+"iacstack resolve --reference v1 --binding checked-probe-v1\n","execution-binding"),
            step("verify",validate+"printf '%s' 'mcp-local-probe-v1' >/tmp/probe\ntest \"$(cat /tmp/probe)\" = mcp-local-probe-v1\niacstack result --outcome NoChanges --reason LocalProbeVerified\n","execution-result")]}},"argoproj.io/v1alpha1"))
    if part != "resources": raise ValueError("invalid part")
    return {"kind":"List","apiVersion":"v1","items":items}

if __name__=="__main__":
    print(json.dumps(fixture(*sys.argv[1:])))
