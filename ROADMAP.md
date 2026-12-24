# Contract backlog for David

These are proposals for review. No controller, CLI, policy engine, CRD or release change accompanies them.

## 1. Delegable manual retry

**Problem and motivation.** The [RFC-005 retry design](https://github.com/iacstack/iac-stack-controller/blob/main/docs/design/rfc-005-change-windows.md#9-retry-manual-seguro-e-delegável) describes an administrative annotation in v0.5.0. The [published triggers](https://github.com/iacstack/iac-stack-controller/blob/v0.5.0/docs/reconciliation-triggers.md) do not expose a narrowly delegable request for the original failure. A fresh run loses the original operation identity.

**Value and proposal.** Let an operator request a new attempt for a proven terminal technical failure through an immutable, idempotent retry resource and official CLI. Bind stack, revision, original request, execution, Workflow UID, prior claim outcome and trigger. Recheck eligibility, policy and approvals.

**Alternative, impact and risk.** Keep administrative recovery outside MCP. Expose Unsupported until a versioned contract and negative tests exist. An additive API preserves current clients. Unknown closure, reused authorizations and non-idempotent side effects must remain fail-closed.

## 2. Revision-bound reconciliation and delivery attribution

**Problem and evidence.** The [slot schema](https://github.com/iacstack/iac-stack-controller/blob/v0.5.0/config/crd/reconcile-request.yaml) binds stackUID and sequence. Slot CAS cannot atomically test the other object's generation or revision. A competing writer can advance to the same intended number. The [trigger contract](https://github.com/iacstack/iac-stack-controller/blob/v0.5.0/docs/reconciliation-triggers.md) permits coalescing.

**Motivation, value and proposal.** Some teams need to know exactly which reviewed intention ran after uncertain delivery. Evaluate an additive immutable pinned check request with a stable event identity, actor from audit, attempt UID and durable disposition.

**Alternative, impact and risk.** Today re-read at submission, test the slot and show uncertainty. Disable reconcile grants where latest-intent behavior is unacceptable. Preserve the existing coalescing slot for compatibility. Avoid creating duplicate executions or granting new target access.

## 3. Retained attempt history and policy metadata

**Problem and evidence.** [Execution diagnostics](https://github.com/iacstack/iac-stack-controller/blob/v0.5.0/docs/iacstack-execution-contract.md) bind policy to a Workflow UID. [Individual request status](https://github.com/iacstack/iac-stack-controller/blob/v0.5.0/docs/run-request-api.md) retains only a projection. The Kind test advanced the stack and the old Workflow could no longer be queried through the current-attempt path. No standardized historical policy profile or complete retry timeline is available.

**Motivation, value and proposal.** Support incident review with an optional bounded, redacted attempt index carrying immutable UIDs, trigger provenance, timestamps, typed policy profile/digest and authorized evidence references.

**Alternative, impact and risk.** Show retained request records, latest slot receipt and current attempt only. Keep the new view additive and separately authorized. Cross-tenant disclosure, retention cost and stale attribution require explicit limits. Local Policy Gate evaluation remains outside this integration.

## 4. Explain blocked completion and runner capability

**Problem and evidence.** In the v0.5.0 Day-2 negative test, verifying an absent local agent failed at the Workflow level. The request and CLI reported Blocked / InvalidExecutionContract with finishedAt. The [request contract](https://github.com/iacstack/iac-stack-controller/blob/v0.5.0/docs/run-request-api.md) also permits Blocked without known closure. Kubernetes discovery alone does not establish runner claim support.

**Motivation, value and proposal.** An additive public capability view and a typed closure indicator would help clients distinguish a completed block from lost execution. Consider a documented CLI example covering both and a versioned capability for supported operations and runner authorization.

**Alternative, impact and risk.** Pin and qualify installations, preserve recorded states, and require finish evidence before reporting terminal blockage. Existing clients can ignore additive fields. A false closure signal could lead to unsafe recovery. Capabilities must never grant permissions.
