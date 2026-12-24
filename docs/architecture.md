# Architecture and compatibility

Two local independent Go MCP SDK stdio servers run with distinct modules, binaries, profiles and trust boundaries. [RFC-006](https://github.com/iacstack/iac-stack-controller/blob/main/docs/design/rfc-006-mcp-integration.md) is design context; see [ADR index](adr/README.md) ([historical review #6](https://github.com/iacstack/iacstack-mcp/pull/6)).

| Component | Owns | Does not own |
| --- | --- | --- |
| Stack MCP | Bounded authorized queries, evidence projection and consent-bound requests | Desired Git state, spec/status edits, execution, approval, provider access |
| Policy Gate MCP | Verified local CLI invocation, deterministic result projection, sanitized SARIF | Kubernetes, provider calls, policy decisions by AI, approval or apply |
| Controller / engines | Reconciliation, execution lifecycle and bound results | MCP/model trust |
| Policy Gate | Deterministic policy evaluation | Deployment or human approval |

Read [Stack security](security.md), [local configuration](local.md), [retry contract](retry-development.md), [Gate security](../policy-gate/security.md), [Gate guide](../policy-gate/README.md) and [qualification](../QUALIFICATION.md).

| Contract | Current v0.1.0 scope |
| --- | --- |
| Controller v0.5.0 | Read-only and opt-in reconcile/OnDemand; Argo Workflow evidence. Retry/drift windows unsupported. |
| Pinned historical development contract | Narrow retry on explicitly verified development profile only. |
| Controller v0.6.0 | Blocked pending official publication and joint qualification. Not inferred from candidate or discovery. |
| Policy Gate v1.2.1 | Local Linux amd64 verified CLI schema 1; plan/IAM review, optional sanitized SARIF. |
| Tekton evidence | No qualified MCP adapter; controller qualification does not imply MCP parity. |
| Linux arm64 | Compile-only. |

After official Controller v0.6 publication, verify exact chart, binary, runner, CLI and CRD pins/digests. Design targeted proofs for delegated retry eligibility, drift windows and nextAllowedWindow, actual approval and policy result bound to UID, stale evidence, safe non-replay and terminal tracking. A new engine evidence adapter requires review. Keep consent, read-only default, immutable request/RBAC checks and fail-closed compatibility. Do not weaken them or infer a result from native executor state.

See [CI/CD](ci-cd.md), [EKS sandbox](eks-lab.md), [release scope](../RELEASE.md) and [qualification](../QUALIFICATION.md).
