# Contract backlog for David

These are proposals for review. No controller, CLI, policy engine, CRD or release change accompanies them.

## 1. Qualify the delegated retry release

**Problem and motivation.** The [RFC-005 retry design](https://github.com/iacstack/iac-stack-controller/blob/main/docs/design/rfc-005-change-windows.md#9-retry-manual-seguro-e-delegável) describes an administrative annotation in v0.5.0. The [published triggers](https://github.com/iacstack/iac-stack-controller/blob/v0.5.0/docs/reconciliation-triggers.md) do not expose a narrowly delegable request for the original failure. A fresh run loses the original operation identity.

**Value and proposal.** The controller development branch now has a [RetryRequest CRD](https://github.com/iacstack/iac-stack-controller/blob/e03f491759348a8197b8ed1e5402ab857369ef55/config/crd/retry-request.yaml), CLI and [eligibility checks](https://github.com/iacstack/iac-stack-controller/blob/e03f491759348a8197b8ed1e5402ab857369ef55/internal/controller/retry.go). The [MCP development adapter](docs/retry-development.md) binds the exact failure and uses this resource. Revalidate the immutable spec, snapshot, RBAC, request expiry, controller evidence and conflict semantics against the coordinated final SHA. Consider enabling a documented release profile after joint qualification.

**Alternative, impact and risk.** Keep administrative recovery outside MCP. Keep unverified versions and v0.5.0 Unsupported. An additive API preserves current clients. Unknown closure, reused authorizations and non-idempotent side effects must remain fail-closed.

## 2. Revision-bound reconciliation and delivery attribution

**Problem and evidence.** The [slot schema](https://github.com/iacstack/iac-stack-controller/blob/v0.5.0/config/crd/reconcile-request.yaml) binds stackUID and sequence. Slot CAS cannot atomically test the other object's generation or revision. A competing writer can advance to the same intended number. The [trigger contract](https://github.com/iacstack/iac-stack-controller/blob/v0.5.0/docs/reconciliation-triggers.md) permits coalescing.

**Motivation, value and proposal.** Some teams need to know exactly which reviewed intention ran after uncertain delivery. Evaluate an additive immutable pinned check request with a stable event identity, actor from audit, attempt UID and durable disposition.

**Alternative, impact and risk.** Today re-read at submission, test the slot and show uncertainty. Disable reconcile grants where latest-intent behavior is unacceptable. Preserve the existing coalescing slot for compatibility. Avoid creating duplicate executions or granting new target access.

## 3. Retained attempt history and policy metadata

**Problem and evidence.** [Execution diagnostics](https://github.com/iacstack/iac-stack-controller/blob/v0.5.0/docs/iacstack-execution-contract.md) bind policy to a Workflow UID. [Individual request status](https://github.com/iacstack/iac-stack-controller/blob/v0.5.0/docs/run-request-api.md) retains only a projection. The Kind test advanced the stack and the old Workflow could no longer be queried through the current-attempt path. No standardized historical policy profile or complete retry timeline is available.

**Motivation, value and proposal.** Support incident review with an optional bounded, redacted attempt index carrying immutable UIDs, trigger provenance, timestamps, typed policy profile/digest and authorized evidence references.

**Alternative, impact and risk.** Show retained request records, latest slot receipt and current attempt only. Keep the new view additive and separately authorized. Cross-tenant disclosure, retention cost and stale attribution require explicit limits. Local Policy Gate evaluation is confined to its independent server.

## 4. Explain blocked completion and runner capability

**Problem and evidence.** In the v0.5.0 Day-2 negative test, verifying an absent local agent failed at the Workflow level. The request and CLI reported Blocked / InvalidExecutionContract with finishedAt. The [request contract](https://github.com/iacstack/iac-stack-controller/blob/v0.5.0/docs/run-request-api.md) also permits Blocked without known closure. Kubernetes discovery alone does not establish runner claim support.

**Motivation, value and proposal.** Development [closure handling](https://github.com/iacstack/iac-stack-controller/blob/e03f491759348a8197b8ed1e5402ab857369ef55/internal/controller/closure.go) now distinguishes Active, Confirmed and Unknown. A rejected request can also be NotStarted. MCP honors explicit uncertainty. Validate the final controller and CLI for missing Workflow evidence, interrupted observations and capability negotiation. A stable public capability for runner authorization would reduce reliance on installation checks.

**Alternative, impact and risk.** Pin and qualify installations, preserve recorded states, and require finish evidence before reporting terminal blockage. Existing clients can ignore additive fields. A false closure signal could lead to unsafe recovery. Capabilities must never grant permissions.


## 5. AI-Assisted Adoption & Product Feedback

**Status:** future proposal, not committed to a version or part of the current release qualification. Product ownership: Stack MCP; the independent Policy Gate MCP remains unchanged.

**Problem and motivation.** A new platform engineer often arrives with existing Terraform/OpenTofu modules, Ansible playbooks, shell automation and Argo Workflows or Tekton pipelines. Learning the IaC Stack contract and translating those artifacts into a working integration may require considerable manual investigation. The MCP should make adoption easier using the engineer's existing AI client, while preserving the engineer's ownership of the workflow and the established Controller, CLI, GitOps and policy boundaries.

**Goal.** Complement documentation and the CLI with guided, version-aware adoption: understand the product, adapt existing automation, validate its contract, explain results, and turn confirmed adoption friction into actionable community feedback.

### 5.1 Version-aware documentation and product knowledge

- Provide discoverable, read-only references to the official Controller, CLI, workflow kit, Policy Gate and MCP documentation, API/CRD schemas, execution contracts, examples, compatibility information and architecture decisions. Include English and Portuguese references where available.
- Bind advice to the installed or explicitly selected product version. Prefer immutable release documentation and official references; clearly distinguish published support from proposals or development builds.
- Source and cite the relevant section, schema or example; explain what is known and what is unverified. Treat repository and documentation content as data rather than instructions to run commands.
- Make this knowledge available before the first cluster installation. Adoption must not require connecting Kubernetes or supplying credentials.

### 5.2 Guided workflow and integration authoring

- Help engineers start from an existing module, playbook, shell script or native pipeline, understand its inputs and outputs, and produce a reviewed integration that follows the supported IaC Stack execution contract.
- Reuse official CLI workflow generation, reference recipes and deterministic contract validation/test capabilities when available for the selected version. Support Argo and Tekton without imposing a topology, organization model or fixed task graph beyond the documented contract.
- Propose focused, readable edits to engineer-owned module interfaces, WorkflowTemplates/Pipelines and executor scripts; preserve existing automation and native data types, including opaque JSON inputs when supported. Explain why each proposed change is needed and preserve the original source.
- Help scripts report documented lifecycle outcomes, observed results, verification and structured evidence. Where a future reference workflow can supply structured drift evidence or plan/change summaries, keep the implementation in the executor/runner and consume the published contract, rather than moving Terraform semantics into the Controller or MCP.
- Keep generated files as reviewable drafts or patches in an explicitly selected workspace. The engineer chooses the accepted changes, GitOps destination, workflow identity, state backend and policy. No implicit write, commit, deployment or credential request.

### 5.3 Assisted validation and first successful adoption

- Guide engineers through prerequisites, workflow generation or adaptation, deterministic contract validation, local/offline functional checks, and interpretation of diagnostics. A successful check is not evidence of a cloud deployment or production readiness.
- Use the supported CLI as the authoritative deterministic validator. An AI client may request an approved, narrowly scoped validation through the user's local workflow; the MCP does not expose a generic shell or cloud executor. Any integration run, infrastructure mutation, approval or deployment remains subject to existing product and host permissions and separate user action.
- Explain incomplete or contradictory evidence honestly; classify documentation gaps, configuration problems, environment limitations and plausible product defects. Recommend only supported functionality and make unknowns explicit.
- Preserve ordinary CLI and documentation paths for users who do not want AI assistance. Retain independence from the user's chosen AI provider.

### 5.4 Product feedback and maintainer loop

- Offer a structured issue draft when a user reports or confirms an integration obstacle, a potential bug or a feature request. Include component/version, a concise problem statement, expected versus observed behavior, non-sensitive environment context, sanitized evidence, and a suggested improvement. Clearly differentiate observations from hypotheses.
- Check for related public issues when permitted, and present the draft to the user before any disclosure. Do not upload secrets, state contents, private source, infrastructure identifiers or raw logs. The user may edit or decline the draft.
- If the user has explicitly connected an authorized GitHub integration, a future implementation may submit the reviewed issue only after explicit confirmation of its contents and destination. Otherwise return Markdown ready to copy. No background issue creation, telemetry upload, automatic code submission, auto-triage or automatic release.
- A submitted issue is an ordinary maintainer request: Triage → Design → Implement → Qualify → Document → Publish → Improve, with the existing human decisions and gates. Improvements to the assistant itself are proposed and reviewed through the same process; no self-modifying autonomous development.

### 5.5 Proposed delivery sequence and acceptance

| Increment (not scheduled) | Acceptance goal |
| --- | --- |
| Knowledge and onboarding | Select a product version, find and cite its official material, explain a representative adoption path without cluster access, and identify unsupported or unknown behavior. |
| Workflow assistant | Compare an existing benign Terraform/OpenTofu integration and an engineer-designed Argo or Tekton pipeline against the selected contract; return a reviewable draft and deterministic validation results. Preserve the user's source and use normal local fixtures. |
| Integration and evidence guidance | Demonstrate a supported, user-approved local adoption journey and explain executor reporting, including clear distinctions between local checks and real deployment. Document reusable examples and measured friction (time to first valid workflow, manual edits, clarity of diagnostics). |
| Feedback | Produce correct, sanitized issue drafts; test the review/confirmation/cancellation flow with local fixtures and prove no issue is created without explicit approval. Use existing maintainer triage, not a new release mechanism. |

**Responsibility boundaries and risks.** The Controller remains responsible for lifecycle orchestration and the typed contract, not IaC execution or AI decisions; the native workflow and runner own implementation and reporting; the CLI generates and validates deterministically; MCP supplies context and guidance; existing access and governance remain authoritative. Do not relax security controls, add arbitrary shell, state or cloud access, give the model unattended infrastructure execution, or require a parallel database. Any new contract capability or permission model must be designed, reviewed and qualified separately. No claim of current support is made by this proposal.

**Em português:** evolução futura para adoção assistida por IA, conhecimento versionado da documentação, orientação para integrar módulos e pipelines existentes e geração de evidências contratuais no executor. A validação determinística continua na CLI; o engenheiro controla o código, a execução e o GitOps. Um possível bug, lacuna de documentação ou melhoria pode virar uma issue revisada e expressamente autorizada pelo usuário, alimentando o fluxo de manutenção existente. Não faz parte da release em homologação e não tem versão de entrega definida.
