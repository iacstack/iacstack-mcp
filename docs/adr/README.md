# Architecture Decision Records

These retrospective records document established product design decisions as of 2026-12-24 UTC. The date is the record date, not an inferred original decision date. **Accepted** documents architecture, not a release claim; verify qualification and supported versions separately. RFC-006 remains design context and does not by itself establish released capabilities. Preserve accepted decisions and record changes in a new ADR, linking any superseded record. Proposed decisions need maintainer approval before implementation.

| ADR | Status | Decision |
| --- | --- | --- |
| [0001](0001-independent-local-servers.md) | Accepted | Independent local Go MCP servers |
| [0002](0002-stack-diagnostics.md) | Accepted | Scoped read-only Stack diagnostics |
| [0003](0003-delegated-requests.md) | Accepted | Narrow opt-in delegated Stack requests |
| [0004](0004-retry-capability.md) | Accepted | Retry is a gated controller capability |
| [0005](0005-deterministic-policy-review.md) | Accepted | Local deterministic policy review and sanitized evidence |
| [0006](0006-release-evidence.md) | Accepted | Shared release with independent qualification and artifacts |
| [0007](0007-single-candidate-promotion.md) | Accepted | Promote one immutable Actions candidate without rebuilding |

See [release scope](../../RELEASE.md), [qualification](../../QUALIFICATION.md) and [contract backlog](../../ROADMAP.md) for current evidence and unapproved proposals.

- [ADR 0008 · stack-typed-requests-and-evidence](0008-stack-typed-requests-and-evidence.md) · Accepted
- [ADR 0009 · Local component versions](0009-local-component-versions.md) · Accepted for development
- [ADR 0010 · Stack-only promotion](0010-stack-release.md) · Scoped to 0.2.0

- [0011 · Proposed independent Gate MCP 0.2.0 distribution](0011-gate-independent-release.md) (draft; maintainer review required).
