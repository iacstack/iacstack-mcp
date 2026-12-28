# Stack Tools V2

Development design. Availability depends on independently verified runtime and artifact pins.

- [ADR 0008 · stack-typed-requests-and-evidence](../adr/0008-stack-typed-requests-and-evidence.md) · Accepted

Preserve stack/v1 and the separate legacy consent path. list_stacks uses authorized pages and opaque continuation. Strict age requires confirmed Detected coverage exceeding 86400 seconds. Unknown coverage cannot match. get_stack_status separates observed review binding from approval delivery and technical authorization.

When explicitly enabled, request_check pins target, integration, resolution and non-mutating operation. Never substitute reconciliation. The independently signed proposal expires within 120 seconds and binds exact typed values, nonce, caller, audience, resource versions and destination. Unverified combinations stay disabled. Resolve lost responses from the durable reservation and exact spec before any new operation.

## Per-target activation

The server starts read-only. A write grant needs an independently verified destination and exact stack identity. Configure native with the pinned bundle digest, revision, controllerSHA256, crdsSHA256, runnerSHA256, integrationHash, engine and readersVerified. Only mark continuous for an eligible target. These pins are operator attestations. No client can enable itself through discovery.

Grant check explicitly and restrict typedOverrides to the intersection of operator and stack enumerations. Reconcile, run, retry and check remain separate capabilities. Use the independent confirmation client. An unavailable check cannot fall back to a mutable operation. Keep legacy readers during rollback and stop new grants until all active readers can handle existing data.

For list_stacks use team, environment and continuousDriftOver24h together. Continue through empty filtered pages while next is present. Accumulate authorized rows and retain partial coverage. The per-row remediationBlocker separates Approval, Window, Dependency, Failure and Unknown. A graph edge establishes potential exposure only. Verify a specific effect with its own receipt.

## Receipt interpretation

For check requests preserve the submitted name and UID. Confirm operation Check, stack identity, observed generation and event ID before using a phase. Success also needs a confirmed closure, finish timestamp, workflow identity and NoChanges or ChangesDetected. A failed workflow can finish with confirmed closure. Neither a transport acknowledgment nor an incomplete execution proves success. Use a distinct consent and receipt per target, including after partial completion of a list.

Tekton step selectors are scoped to an owned TaskRun and individual step. The reader verifies the relationship to the PipelineRun and pod before requesting the selected log. Missing ownership evidence stays unavailable.

The example terminal client accepts local_read_checks with an arguments object containing receipts, an array of 1–20 name and uid pairs from earlier individual submissions. The client only calls get_operation_result with kind check. Duplicate pairs share one read. Input positions survive missing, ambiguous or denied responses as Unknown. No batch tool is registered on the server.
