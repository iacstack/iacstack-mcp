# Architecture and compatibility

Two local independent Go MCP SDK stdio servers run with distinct modules, binaries, profiles and trust boundaries. [RFC-006](https://github.com/iacstack/iac-stack-controller/blob/main/docs/design/rfc-006-mcp-integration.md) is design context; see [ADR index](adr/README.md) ([historical review #6](https://github.com/iacstack/iacstack-mcp/pull/6)).

| Component | Owns | Does not own |
| --- | --- | --- |
| Stack MCP | Isolated offline authoring, bounded authorized queries, evidence projection and consent-bound requests | Desired Git state, spec/status edits, execution, approval, provider access |
| Policy Gate MCP | Verified local CLI invocation, deterministic result projection, sanitized SARIF | Kubernetes, provider calls, policy decisions by AI, approval or apply |
| Controller / engines | Reconciliation, execution lifecycle and bound results | MCP/model trust |
| Policy Gate | Deterministic policy evaluation | Deployment or human approval |

Read [Stack security](security.md), [local configuration](local.md), [retry contract](retry-development.md), [Gate security](../policy-gate/security.md), [Gate guide](../policy-gate/README.md) and [qualification](../QUALIFICATION.md).

| Contract | Released baseline and separate review candidate |
| --- | --- |
| Controller v0.5.0 | Read-only and opt-in reconcile/OnDemand; Argo Workflow evidence. Retry/drift windows unsupported. |
| Pinned historical development contract | Narrow retry on explicitly verified development profile only. |
| Controller v0.8.5 | Stack 0.2.0 candidate only. [Offline and connected boundaries](adoption-085.md), [test matrix](qualification-085.md). No compatibility inferred for intervening versions. |
| Policy Gate v1.2.1 | Local Linux amd64 verified CLI schema 1; plan/IAM review, optional sanitized SARIF. |
| Tekton evidence | Stack 0.2.0 candidate projects bound PipelineRun children and single identifiable container logs. |
| Linux arm64 | Compile-only. |

Review the [candidate design](design/stack-adoption-085.md) and [remaining limitations](../ROADMAP.md). Offline tools have no cluster client. Connected tools cannot invoke the CLI. Both consume versioned public contracts. The engine is a source of evidence. Completion depends on the controller receipt.

See [CI/CD](ci-cd.md), [EKS sandbox](eks-lab.md), [release scope](../RELEASE.md) and [qualification](../QUALIFICATION.md).
