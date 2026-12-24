# ADR 0003 — Narrow opt-in delegated Stack requests

- Status: Accepted
- Recorded (UTC): 2026-12-24 (retrospective; not an original decision date)
- Product: IaC Stack MCP / IaC Policy Gate MCP
- Baseline: [MCP v0.1.0](https://github.com/iacstack/iacstack-mcp/releases/tag/v0.1.0), source `d8c078cfd83dd5e6d35604be509dafc301bff228`.
- Related design: [RFC-006](https://github.com/iacstack/iac-stack-controller/blob/main/docs/design/rfc-006-mcp-integration.md), which is a proposal, not release evidence.
- Decision provenance: maintainer-approved design and the published component contracts cited below.

## Context and problem

Operators want a diagnostic assistant to request legitimate actions without creating an alternate deployment path or fighting declarative GitOps reconciliation.

## Options considered

- Allow general Stack patches, direct Workflow creation, shell execution or automatic approvals.
- Keep all operations outside MCP even when the source product has a safe request API.
- Delegate only explicitly reviewed commands to existing controller-owned requests.

## Decision

Operations default off. A protected opt-in profile and independent review are required: prepare a short-lived canonical proposal, bind it to the authenticated principal, target UID/generation/revision, relevant resource versions, exact payload, impact and nonce, and require a one-use signature from a separate operator reviewer. A model-supplied Boolean, free text or spoofable client identity cannot authorize a write. Check discovery, live identity and effective Kubernetes permission both at preparation and submission; the API server authorizes the actual mutation.

Allow only a compare-and-swap sequence increment on a pre-created reconciliation slot, or creation of an immutable named OnDemand request for approved inputs constrained by the intersection of administrator and controller rules. Track the actual request UID and evidence; never automatically submit a new ID after ambiguous delivery. A private durable local deduplication ledger and same-name readback reduce duplicate requests. Controller ownership of reservation, approval, policy, technical authorization, exclusivity and execution remains intact.

No YAML/Git modification, Stack creation or deletion, Stack spec/status update, direct apply, policy bypass, approvals, arbitrary commands, state changes or bulk mutation. The user can still change desired configuration through Git and let Argo CD or another reconciler synchronize it.

## Consequences and guarantees

The slot is a latest-intent check, not an atomic execution of a pinned stack revision: slot CAS cannot atomically pin another object's generation, and sequence increments may coalesce. Disable it where such semantics are unacceptable. Request creation does not prove completion, and the local ledger does not guarantee exactly-once provider effects. Kubernetes create RBAC cannot constrain stackRef by resourceNames; isolate namespaces or enforce target/parameter policy independently at admission. Unknown closure and unknown delivery fail closed.

## Validation

[Security and confirmation](../security.md), [local guide](../local.md) and [qualification](../../QUALIFICATION.md) document checks for same-name recovery, stale identities, forged/replayed confirmation and revoked permissions.

## Related decisions

[ADR 0002](0002-stack-diagnostics.md), [ADR 0004](0004-retry-capability.md), [contract backlog](../../ROADMAP.md).
