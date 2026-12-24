# ADR 0004 — Retry is a gated controller capability

- Status: Accepted
- Recorded (UTC): 2026-12-24 (retrospective; not an original decision date)
- Product: IaC Stack MCP / IaC Policy Gate MCP
- Baseline: [MCP v0.1.0](https://github.com/iacstack/iacstack-mcp/releases/tag/v0.1.0), source `d8c078cfd83dd5e6d35604be509dafc301bff228`.
- Related design: [RFC-006](https://github.com/iacstack/iac-stack-controller/blob/main/docs/design/rfc-006-mcp-integration.md), which is a proposal, not release evidence.
- Decision provenance: maintainer-approved design and the published component contracts cited below.

## Context and problem

Repeating a failed operation must retain the original action's identity and not lose the approval, snapshot or target semantics. The published Controller v0.5.0 lacks a narrowly delegable manual retry contract.

## Options considered

- Use a legacy administrative annotation or substitute a fresh OnDemand event.
- Expose retry unconditionally based on discovery or client expectations.
- Require an explicitly supported, verified controller contract and live eligibility.

## Decision

For the v0.1.0 MCP release, v0.5.0 manual retry and drift windows are unsupported; no fallback run or administrative override. Retry remains disabled by default. Separately pinned development controller contracts may expose the narrow immutable `IaCStackRetryRequest` path, following the controller's eligibility and closure rules. The joint qualified candidate is `af0d649836f501a9d2e931a20eec309da84dc689`, not evidence of a future published controller version. An operator must verify the actual installed controller, CRDs, runner and CLI; discovery alone cannot attest a binary.

Bind confirmation to the failed Workflow UID, original attempt/sequence, origin, frozen intent/snapshot hashes and original RunRequest UID when applicable. Require explicit eligibility and, for the joint candidate, confirmed closure. A new request retains the old individual request's result, has deterministic identity, refuses override or replacement names, and observes a distinct attempt. Missing capability or proof means unavailable; a capability grants no RBAC permission.

## Consequences and guarantees

Compatibility is explicit per qualified version, not guessed from RFC text or SemVer. A future released controller requires fresh compatibility qualification and a reviewed profile before distribution claims change. Read the controller's status and contract instead of duplicating retry business rules in MCP. Retain uncertainty when a request is accepted without a terminal observation.

## Validation

[Development retry](../retry-development.md) and [joint qualification](../../QUALIFICATION.md) document negative capability checks, Continuous and individual retry, concurrency, and preservation of the original result.

## Related decisions

[ADR 0003](0003-delegated-requests.md), [RFC-005](https://github.com/iacstack/iac-stack-controller/blob/main/docs/design/rfc-005-change-windows.md), [contract backlog](../../ROADMAP.md).
