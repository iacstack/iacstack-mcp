# ADR 0001 — Independent local Go MCP servers

- Status: Accepted
- Recorded (UTC): 2026-12-24 (retrospective; not an original decision date)
- Product: IaC Stack MCP / IaC Policy Gate MCP
- Baseline: [MCP v0.1.0](https://github.com/iacstack/iacstack-mcp/releases/tag/v0.1.0), source `d8c078cfd83dd5e6d35604be509dafc301bff228`.
- Related design: [RFC-006](https://github.com/iacstack/iac-stack-controller/blob/main/docs/design/rfc-006-mcp-integration.md), which is a proposal, not release evidence.
- Decision provenance: maintainer-approved design and the published component contracts cited below.

## Context and problem

Agent-friendly access should not embed an AI interface in either product or make policy review depend on a Kubernetes installation.

## Options considered

- Embed MCP in the controller or Gate, tying process privileges and releases together.
- Build one combined server, simplifying installation at the expense of isolation and dependencies.
- Maintain two independently installable binaries in one integration repository.

## Decision

Use two independent local stdio servers in a separate repository: `iacstack-mcp` and `iac-policy-gate-mcp`. Each has its own Go module, executable, console, protected profile and permission boundary. Use the official Go MCP SDK (v1.9.1 and protocol 2025-11-25 in this baseline); Stack uses Kubernetes client-go, Gate calls the official CLI. Consume public versioned contracts rather than the internal Go packages of other repositories. No HTTP listener, LLM or MCP SDK belongs in the core reconciler or policy engine. The first Stack release combines diagnostic and narrowly authorized operation milestones. Gate was originally deferred in RFC-006 and was subsequently delivered independently within v0.1.0.

## Consequences and guarantees

Either server can be installed alone and evolve independently of the other component and core releases. A shared tag does not imply cross-runtime dependencies. The operators and host, not the model, control profiles and permissions. A new upstream version must be explicitly qualified; optional MCP integrations do not gate core releases.

## Validation

See [module manifests](../../stack/go.mod) and [Gate module](../../policy-gate/go.mod), [README](../../README.md) and [qualification](../../QUALIFICATION.md) for independent builds and stdio verification.

## Related decisions

[ADR 0002](0002-stack-diagnostics.md), [ADR 0005](0005-deterministic-policy-review.md), [ADR 0006](0006-release-evidence.md).
