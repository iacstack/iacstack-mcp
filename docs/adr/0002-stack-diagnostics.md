# ADR 0002 — Scoped read-only Stack diagnostics

- Status: Accepted
- Recorded (UTC): 2026-12-24 (retrospective; not an original decision date)
- Product: IaC Stack MCP / IaC Policy Gate MCP
- Baseline: [MCP v0.1.0](https://github.com/iacstack/iacstack-mcp/releases/tag/v0.1.0), source `d8c078cfd83dd5e6d35604be509dafc301bff228`.
- Related design: [RFC-006](https://github.com/iacstack/iac-stack-controller/blob/main/docs/design/rfc-006-mcp-integration.md), which is a proposal, not release evidence.
- Decision provenance: maintainer-approved design and the published component contracts cited below.

## Context and problem

An agent needs to explain a stack's condition without becoming an executor, reading arbitrary infrastructure state or exposing other tenants' evidence.

## Options considered

- Grant generic cluster reads, shell access and provider state inspection.
- Maintain a parallel execution-history store.
- Project only public, authorized and retained Kubernetes evidence through bounded typed tools.

## Decision

Read-only is the default. Run one private stdio process for an explicitly configured static kubeconfig, logical cluster, authorized namespace and identity. No caller-supplied context, impersonation, credential or arbitrary URL. Kubernetes RBAC governs actual reads. Fleet, dependencies, drift, approvals, requests and current attempts expose only observed facts, with pagination, resource bounds and explicit uncertainty. Dependency traversal follows declared same-namespace `dependsOn`; unauthorized dependencies disclose no name or properties. Use exact Workflow and Pod identity to retrieve bounded sanitized current-step evidence and allowlisted artifact references. The reported policy decision is the recorded evidence of the attempt, not a fresh evaluation.

## Consequences and guarantees

Unknown drift is not healthy, a missing record is not an empty history, and incomplete evidence is not success. No generic shell, state reader, credentials, raw artifact store access, invented topology or permanent history database. Native Kubernetes rights may be broader than the MCP projection, so a protected installation and minimal rights remain mandatory. Current Argo-specific evidence adapters must be separately qualified for other execution engines; controller engine portability does not establish MCP compatibility by itself.

## Validation

[Security contract](../security.md), [Kind qualification](../qualification.md) and [joint qualification](../../QUALIFICATION.md) verify restricted identity, pagination, dependency visibility, denied logs and stale Workflow refusal.

## Related decisions

[ADR 0001](0001-independent-local-servers.md), [ADR 0003](0003-delegated-requests.md), [contract backlog](../../ROADMAP.md).
