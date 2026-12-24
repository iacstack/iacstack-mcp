# RFC-006 implementation note · delegated retry in development

[English](#english) · [Português](#uso-em-português) · [Evidence](#development-evidence)

## English

For combined qualification the [controller pin](https://github.com/iacstack/iac-stack-controller/tree/af0d649836f501a9d2e931a20eec309da84dc689) is `af0d649836f501a9d2e931a20eec309da84dc689`. The earlier development evidence below remains specific to its commits.

This is the Stack MCP side of [RFC-006](https://github.com/iacstack/iac-stack-controller/blob/main/docs/design/rfc-006-mcp-integration.md). The [controller development record](https://github.com/iacstack/iac-stack-controller/blob/e03f491759348a8197b8ed1e5402ab857369ef55/docs/design/rfc-005-007-development.md), [immutable resource](https://github.com/iacstack/iac-stack-controller/blob/e03f491759348a8197b8ed1e5402ab857369ef55/config/crd/retry-request.yaml), [CLI](https://github.com/iacstack/iac-stack-controller/blob/e03f491759348a8197b8ed1e5402ab857369ef55/internal/cli/retry.go) and [controller predicate](https://github.com/iacstack/iac-stack-controller/blob/e03f491759348a8197b8ed1e5402ab857369ef55/internal/controller/retry.go) define the development behavior. RFC text alone enables nothing. The MCP module imports no controller internals.

| Verified installation | Retry behavior |
| --- | --- |
| Controller v0.5.0, no pin, unknown pin, insufficient discovery | `manualRetry=Unsupported`. No retry tool. Never use the legacy annotation or a replacement RunRequest. |
| `39539fc45fab413bbf6b64b2ef5909c80e5d18f1` | First development contract. A finish time, identified Workflow and explicit eligibility are required. It predates the closure field. |
| `e03f491759348a8197b8ed1e5402ab857369ef55` | Same wire spec. The previous execution must also report `closure=Confirmed`. A rejection before reservation reports `NotStarted`. |
| `af0d649836f501a9d2e931a20eec309da84dc689` | Joint candidate. Requires the same confirmed closure, caller-independent snapshot and UID-bound receipt. No automatic compatibility with future versions. |

An operator verifies the actual controller, CRDs, CLI and runner out of band. The configured SHA selects a compatible contract. Discovery checks the served namespaced resource, kind and verbs. It cannot attest the installed binary. On a supported installation `ReadOnly` allows named reads subject to RBAC. `Development` means that the matching client and grant passed the initial identity and create checks. Preparation and submission each check live access again. A capability is never authorization for a target.

### Configure and review

Use the [local console and separate reviewer](local.md#optional-operations), MCP 2025-11-25 and the [isolation rules](security.md). Give the service identity get on the intended stack, get and create on `iacstackretryrequests` in its isolated namespace, and the self-review and discovery rights. Keep the private key off the client and server. Without a trusted confirmation path keep operations disabled. For a named read only, omit `operations`. Replace all example identifiers independently.

```json
{
  "cluster":"lab",
  "context":"lab",
  "namespace":"retry-lab",
  "retryContract":"af0d649836f501a9d2e931a20eec309da84dc689",
  "operations":{
    "client":"stack-console",
    "clientVersion":"1",
    "ledger":"/var/lib/stack-mcp/ledger",
    "reviewerPublicKey":"REPLACE_WITH_PUBLIC_DER_BASE64",
    "username":"system:serviceaccount:day2-operations:operator",
    "userUID":"replace-principal-uid",
    "targets":{
      "individual":{
        "uid":"replace-stack-uid",
        "generation":1,
        "revision":"probe-v1",
        "retry":true,
        "impact":"Repeat the frozen local probe after its technical failure before claim."
      }
    }
  }
}
```

Read the current failure in the same console session. A missing eligibility value means unknown. If false, inspect `retryBlockedReason`. For true, independently verify the attempt and use the failed Workflow UID as `executionUID`. No caller-selected name, override, slot or new run is accepted.

```jsonl
{"name":"capabilities","arguments":{}}
{"name":"get_stack_status","arguments":{"name":"individual"}}
{"name":"prepare_operation","arguments":{"kind":"retry","stack":"individual","executionUID":"replace-failed-workflow-uid"}}
```

Send only `data.ticket` to the independent reviewer. Run `iacstack-confirm -key reviewer.key` there. Check principal, target UID, generation, revision, resource version, Workflow name and UID, sequence, attempt, origin, intent and snapshot hashes, original RunRequest UID when present and impact. Verify what the hashes refer to against trusted records. Decline if the frozen action is unclear. The ticket contains no resolved source, base inputs, overrides for retry or approval token. The fresh challenge authorizes a single submission for 120 seconds. Return only the nonce and signature.

```jsonl
{"name":"request_retry","arguments":{"nonce":"replace-nonce","signature":"replace-signature"}}
{"name":"get_request","arguments":{"kind":"retry","name":"retry-replace-failed-workflow-name"}}
{"name":"get_operation_result","arguments":{"kind":"retry","name":"retry-replace-failed-workflow-name","uid":"replace-retry-request-uid"}}
```

Use the returned `data.reference` and a bounded polling loop. The name is `retry-` followed by the original Workflow name. After uncertain delivery inspect that exact name and compare `previousExecution`. A conflicting spec or changed UID invalidates the receipt. Do not resubmit on timeout. An accepted request can still be waiting for a Workflow UID. Confirm the next sequence and attempt, distinct Workflow UID, observed generation, finish time and `terminalObserved`. Unknown closure, lost execution or an interrupted observation cannot establish a completed execution. A terminal `Rejected` request can have no execution. The controller owns reservation, native evidence, authorization and approval. The original individual request retains its outcome. This tool never creates Workflows or updates a stack.

## Uso em português

No perfil protegido, fixe `retryContract` no SHA exato da instalação verificada e autorize `retry` apenas no alvo cadastrado. A v0.5.0 continua sem retry delegável. Use o [console local](local.md#uso-local-em-português) e os exemplos JSON acima. Consulte `capabilities` e `get_stack_status`. Se faltar `retryEligible`, a elegibilidade é desconhecida. Quando for falso, confira `retryBlockedReason`. Só prepare a operação com o UID do Workflow que falhou.

O revisor deve conferir a identidade, o alvo, a revisão, a tentativa anterior, a sequência, a origem, os hashes e o impacto em ambiente independente. Recuse se não puder comprovar a ação original. A assinatura permite apenas solicitar a nova tentativa. O controller decide se pode reservá-la. Envie `nonce` e `signature` na sessão original. Consulte o UID do pedido de retry até `terminalObserved` ou até o prazo local. Se houver incerteza, consulte o mesmo nome e confira `previousExecution`. Não crie outro evento. O pedido OnDemand original conserva o seu resultado.

## Development evidence

Tested on 2026-12-24 UTC. The development code and harness are in [MCP d4c6d6739008ad2d89ae02cf6dc8876f9ec6b555](https://github.com/iacstack/iacstack-mcp/commit/d4c6d6739008ad2d89ae02cf6dc8876f9ec6b555). The [filtered development evidence](evidence/stack-development.txt) includes test events and the CLI comparison. The [original qualification](qualification.md) remains separate. For reproduction use its prerequisites plus GNU tar, then run these commands from `stack` one at a time.

```sh
go test -count=1 ./...
bash e2e/kind.sh released
bash e2e/kind.sh candidate
```

The candidate script builds the controller and CLI and installs the chart from the pinned commit. The Day-2 and retry helper uses the verified v0.5.0 runner base with that CLI and kubectl. The release script uses the unmodified published controller and its own CLI from the v0.5.0 runner. Each script creates one local Kind cluster and private kubeconfig, then removes the cluster and its own helper images. The test client uses the official MCP Go SDK over stdio with the compiled server, an isolated service account and real Kubernetes access reviews.

Counts below use top-level Go tests unless marked as subtests. Nested assertions and retries of a harness bootstrap do not inflate pass counts.

| Run | Pass | Fail | Skip | Observation |
| --- | ---: | ---: | ---: | --- |
| Local Go tests | 15 | 0 | 2 | Both gated Kind tests run separately. Includes 19 eligibility negatives, ambiguous delivery, status mapping and simulated operator challenge. Vet and module verification passed. |
| Published v0.5.0 | 1 | 0 | 0 | TestKind in 118.87 s. Retry unavailable even with a development pin and retry grant. |
| Earlier development `39539fc` | 2 | 0 | 0 | Retry subtests only, 62.15 s. Continuous and individual attempts succeeded. Separate engineering run before explicit closure. |
| Development `e03f491` | 2 | 0 | 0 | TestKind 109.79 s and TestRetryKind 63.11 s, 172.908 s total. Both nested retry cases passed, Continuous 31.46 s and individual 31.66 s. |

| Scenario | Boundary and evidence |
| --- | --- |
| Fleet and dependencies | Real controller conditions across Network → EC2 → Ansible. Network suspended, two dependency holds, pagination 2 + 1. Restricted graph hides Network, list and namespace injection denied. No EC2 instance or playbook. |
| Day-2 operations | Authorized install, same-name recovery, incompatible payload refusal, one slot increment, successful verify, unchanged stack UID and generation. Missing local installation reported Blocked / InvalidExecutionContract. Removed create permission between preparation and delivery. No extra event. |
| Evidence | Current Workflow UID and successful Pod, log tail and artifact reference query. Reader denied logs and stale evidence rejected. Policy remained Unknown. The example emitted no actual report. Positive policy and artifact filtering use contract tests. |
| Eligibility and principal | The included stack-console and candidate CLI agreed on Running / Active / false, then Failed / Confirmed / true. The reader remained ReadOnly. A bad principal UID, missing pin, stale execution, injected override or name, invalid proof, cross-session proof and replay could not authorize a retry. |
| Real retry competition | Argo probe resolved its source then failed before claim. The next attempt required the controller-supplied pinned reference and binding. Two clients with independent test signatures and separate local ledgers competed on each failure. The receipt was deterministic. Each stack reached sequence 2 and attempt 1 with a new Workflow UID. The original OnDemand event remained Failed with the same UID. Success became ineligible with NotTechnicalFailure. |
| Scope | Fault injected by the test template. Real Argo execution, CRDs, controller reservation, API authorization, stdio traffic and signatures. No human sign-off, provider changes, policy evaluation, plan approval, persistent history, post-claim recovery or claims of production readiness. The 24-hour rejection and ambiguous network responses were tested as contract projections, without a live 24-hour wait or a network outage. |

The secondary kubectl observer recorded exactly four Workflows for the two probe stacks, including the two failed originals. It stopped during automatic cleanup while its last individual snapshot still showed Running. The terminal results in this table come from the MCP UID-bound polls completed before teardown.

An early helper image prevented non-root execution and interrupted Day-2 setup and retry prerequisites. The corrected image installs executables with mode 0755 and tests them under UID 10001. A shell quoting error also stopped a release bootstrap before the tests. These attempts are excluded from the passing rows. The 118.87 s release run used a binary built before the final closure refinement. It is retained as a compatibility observation. The original controller never emits the new field.

### Before coordinated qualification

- Freeze all three candidate SHAs together and verify green checks. If the controller changes, compare the CRD, CLI snapshot encoding, origin, closure, rejection and evidence semantics before changing the pin. Rerun the affected Kind paths on the agreed SHA.
- Confirm identity separation, namespace admission or isolation, reviewer custody, persistent ledger and revocation in the integrated client. Leave unverified clients read-only.
- Require one new attempt per eligible failure, unchanged original request, no submission on denial or uncertainty, no evidence from other attempts or tenants, and CLI parity for the agreed status fields.
- Verify the final capabilities contract independently. The MCP discovery result does not rely on proposed RFC-008 or new runner capability fields. Persistent history stays outside the Stack server. The independent Policy Gate server has its own qualification.
