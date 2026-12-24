# ADR 0006 — Shared release with independent qualification and artifacts

- Status: Accepted
- Recorded (UTC): 2026-12-24 (retrospective; not an original decision date)
- Product: IaC Stack MCP / IaC Policy Gate MCP
- Baseline: [MCP v0.1.0](https://github.com/iacstack/iacstack-mcp/releases/tag/v0.1.0), source `d8c078cfd83dd5e6d35604be509dafc301bff228`.
- Related design: [RFC-006](https://github.com/iacstack/iac-stack-controller/blob/main/docs/design/rfc-006-mcp-integration.md), which is a proposal, not release evidence.
- Decision provenance: maintainer-approved design and the published component contracts cited below.

## Context and problem

A single repository simplifies maintaining both integrations, but shipping one must not silently confer compatibility or qualification on the other, or on upstream products.

## Options considered

- Bundle every runtime and policy engine in one installation.
- Derive compatibility from a joint Git tag and use one combined smoke test.
- Publish separate packages under a shared release while retaining explicit per-module build and evidence boundaries.

## Decision

Distribute distinct binaries, consoles, notices, build revision and internal checksums in separate archives; no credential, signing key, upstream Gate CLI or policy bundle is included. Qualify the modules independently using real stdio clients, explicit upstream contract pins, negative cases, module-specific runtime tests and package smoke tests. Use the repository's existing review and manual release workflow with explicit authorization, exact main SHA, passing required package/module checks, checksums and verification of published assets. Ordinary PR and push workflows build/test, not publish. A joint release does not create a runtime coupling.

## Consequences and guarantees

Published archive identity and qualified dependencies remain independently auditable. Any upstream contract change requires reviewing and repeating affected paths before claiming compatibility. Compilation is not runtime validation, release records do not prove production readiness, and an accepted ADR is not a publication instruction.

## Validation

See [release guide](../../RELEASE.md), [build controls](../../scripts/README.md) and [qualification](../../QUALIFICATION.md) for independent build, test and package evidence.

## Related decisions

[ADR 0001](0001-independent-local-servers.md), [ADR 0004](0004-retry-capability.md), [ADR 0005](0005-deterministic-policy-review.md).
