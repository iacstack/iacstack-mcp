# Stack 0.2.0 · candidate design and review boundary

## G1 scope

The maintenance request covers local adoption and bounded operations against [Controller v0.8.5](https://github.com/iacstack/iac-stack-controller/tree/3234ab12ce710f58af09a306e59cb2697152bfac). Source baseline e7080d94747daae142850c86f7995be768da9039 combines the unchanged orchestration candidate 5a0575b and roadmap 0cb3b08. Retain [ADR 0008](../adr/0008-stack-typed-requests-and-evidence.md) and [ADR 0009](../adr/0009-local-component-versions.md). Gate and the released v0.1.0 remain independent. The [Stack-only promotion](../adr/0010-stack-release.md) requires G2. The host enrolls compatible Terraform and OpenTofu images independently by digest. The pinned generator receives that image via `--runner-image`. A separate host declaration covers the optional Gate tooling. Offline checks cannot attest image contents. See [runner qualification](../runner-020.md).

## Before installation

A separate `-offline` process has no Kubernetes client, tools for submitting changes, network discovery, AI backend or ambient CLI lookup. Select v0.8.5 or get an explicit unsupported response. Curated bilingual entries cite immutable product sources, workflow kit, schema, CLI, Gate and historical MCP material. Treat everything read or generated as untrusted data. A bounded public intent builder projects a documented subset of the CRD, including typed dependencies. It cannot prove admission, target existence, profile support or runtime authorization.

Only the official Linux amd64 plugin, enrolled by the operator and checked by digest and version, may generate an isolated draft or evaluate a native file. Permit only fixed generation choices and offline contract validate/test. Reject traversal, symlinks, unbounded files, unknown versions and generic execution. Return generated text for human review. Never echo existing file contents, arbitrary diagnostics, environment, user paths or secrets. A closed vocabulary yields optional Markdown for a human to edit or discard. No issue transport or telemetry.

## Connected use

Keep explicit static kubeconfig, per-session trust, target grants, live RBAC and detached review. The selected release pins do not attest a remote installation. Submit only public resources. Keep independent check, run, slot and retry semantics. Expose public values only with an additional target and UID-bound operator selection and safe value policy. Compare current attempt, generation, confirmed closure and publication provenance. Withhold stale, unknown or unapproved values. This conservative reader can withhold data the controller still considers valid after an operational edit. Execution metadata never authorizes anything.

## Evidence plan

Use offline unit and actual SDK stdio tests, upstream CLI and fixed offline envelopes. Exercise existing sources without changing them. In one disposable Kind installation, validate generated Argo and Tekton definitions and observe controlled native executions. Exercise delegated paths only where the installed profiles permit them. Preserve denial, uncertainty, cancellation and cleanup evidence. A generated document, synthetic envelope and native execution are distinct proofs. Report unavailable capabilities and incomplete paths explicitly. No cloud, publication, external edits or change to release gates.
