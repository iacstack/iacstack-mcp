# ADR 0005 — Local deterministic policy review and sanitized evidence

- Status: Accepted
- Recorded (UTC): 2026-12-24 (retrospective; not an original decision date)
- Product: IaC Stack MCP / IaC Policy Gate MCP
- Baseline: [MCP v0.1.0](https://github.com/iacstack/iacstack-mcp/releases/tag/v0.1.0), source `d8c078cfd83dd5e6d35604be509dafc301bff228`.
- Related design: [RFC-006](https://github.com/iacstack/iac-stack-controller/blob/main/docs/design/rfc-006-mcp-integration.md), which is a proposal, not release evidence.
- Decision provenance: maintainer-approved design and the published component contracts cited below.

## Context and problem

An assistant should help a user interpret policy findings without making security decisions itself, using arbitrary files or needing cluster credentials.

## Options considered

- Let a language model classify risk or approve infrastructure.
- Embed Gate internals or run Terraform/OpenTofu and fetch policies on demand.
- Adapt the official version-pinned Gate CLI with enrolled local inputs and deterministic evidence.

## Decision

Policy Gate MCP is an independent local read-only evaluator for enrolled Terraform/OpenTofu JSON plans and standalone IAM JSON, using the official verified Gate v1.2.1 CLI (schema 1 contract) or an explicitly pinned compatible development build. Protect absolute executable/profile roots, pin executable and policy digests, and choose reviewed profiles and input identifiers rather than client paths or URLs. Refuse traversal, symlinks, unsuitable files, unknown contracts and unverified policy changes. Stage reviewed bytes privately, enforce input/output/time bounds, and return the CLI's actual deterministic findings, decisions and unresolved observations. An advisory verdict is distinct from a deployment decision, and Deny is a completed evaluation, not a technical process failure.

Optional local SARIF export is a sanitized copy of the actual CLI sidecar, bound to the same review and permitted export root. Never infer HCL source positions, reconstruct missing evidence, overwrite output or upload results. Preserve the authoritative Gate JSON in a separately trusted workflow if needed.

## Consequences and guarantees

No Kubernetes or Stack dependency, cloud credentials, provider call, plan/apply, policy approval, effective IAM permissions calculation, LLM decision, arbitrary filesystem read or remote export. A model can explain findings but cannot change them. Private input values and raw errors are not returned. Unknown or failed evaluation provides no implicit approval. Reviews are bounded and short-lived; official packaging is Linux amd64 and requires openat2 plus private executable temporary storage.

## Validation

[Gate README](../../policy-gate/README.md), [security](../../policy-gate/security.md) and [qualification](../../policy-gate/qualification.md) document verified CLI evaluation, bounded inputs and SARIF evidence.

## Related decisions

[ADR 0001](0001-independent-local-servers.md), [ADR 0006](0006-release-evidence.md), [Gate v1.2.1](https://github.com/iacstack/iac-policy-gate/releases/tag/v1.2.1).
