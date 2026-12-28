# Security and contract boundaries

For the [Stack 0.2.0 candidate](adoption-085.md), use separate stdio processes. The offline process receives only public examples and an optional operator-selected plugin and document. Never grant it credentials. The plugin is an independently obtained product, executed by absolute path from a verified private copy. Use an isolated Linux account with private temporary space and host resource controls. CLI limits and a clean environment supplement host isolation. They cannot prevent a client from sending its own data to a model provider. Use the local console with synthetic data for sensitive environments.

The v0.8.5 connected profile adds no CLI execution. Public status reads require live Kubernetes access and an enrolled stack UID, key and allowed value. Users with direct Kubernetes read permissions can still see controller status outside MCP. Keep all published status data public. Deployment pins and reader coverage are operator attestations. Never authorize operations based on discovery, a capability flag, draft or check result.

The [v0.5.0 request API](https://github.com/iacstack/iac-stack-controller/blob/v0.5.0/docs/run-request-api.md), [slot contract](https://github.com/iacstack/iac-stack-controller/blob/v0.5.0/docs/reconciliation-triggers.md) and [execution contract](https://github.com/iacstack/iac-stack-controller/blob/v0.5.0/docs/iacstack-execution-contract.md) govern the released baseline. For the separately pinned development path see [retry](retry-development.md). RFC-005 and RFC-006 are proposals. Kubernetes discovery only proves that the resources are served. Verify controller, CRDs and runner versions as an installation prerequisite.

## Isolation

Run one private stdio process per identity, cluster and namespace. Use a trusted installation and protect its executable, profile, kubeconfig and ledger with OS permissions. Never let an untrusted model execute local programs or modify those files. A host that can read the Kubernetes credential can act independently of MCP. Use a read-only credential if that threat exists. No client-supplied context, server address, impersonation, actor, URL, path or credential is accepted as a tool argument.

| Scope | Minimum rights for the corresponding tools |
| --- | --- |
| Stack namespace | get on iacstacks for status and each visible dependency. list only for fleet |
| Slot | get on iacstackreconcilerequests for its independent projection. Add patch only on pre-created allowed resourceNames |
| Individual events | get on iacstackrunrequests for named reads and submissions. list for history. Add create only with a real target boundary |
| Delegated retry in development | get on iacstackretryrequests for named reads. Add create only in a namespace with an enforced target boundary. No patch, delete, status or list permission is needed |
| Workflow namespace | get on workflows.argoproj.io for steps and allowed artifact names. Also list/get on pods and get on pods/log for the main log tail |
| Operations only | get on the target stack, required named reads, create on authentication.k8s.io/selfsubjectreviews and authorization.k8s.io/selfsubjectaccessreviews, and API discovery. The authenticated identity must have a stable UID |

Example namespaced Role rules for one approved target. Remove the last rule and patch for read-only access. Omit list when only named reads are authorized. Keep Workflow rights separate.

```yaml
rules:
- apiGroups: [iacstack.io]
  resources: [iacstacks]
  resourceNames: [local-day2]
  verbs: [get]
- apiGroups: [iacstack.io]
  resources: [iacstackreconcilerequests]
  resourceNames: [local-day2]
  verbs: [get, patch]
- apiGroups: [iacstack.io]
  resources: [iacstackrunrequests]
  verbs: [get, list]
- apiGroups: [iacstack.io]
  resources: [iacstackrunrequests]
  verbs: [create]
```

**Namespace isolation matters.** Kubernetes create does not restrict stackRef through resourceNames. Use an isolated namespace containing only allowed targets, or independently enforce target and parameter policy at admission. List grants visibility to the entire resource collection in that namespace. Do not grant generic Stack writes, status writes, approval, Secrets, artifact stores, Workflow changes, Pod exec, or cloud permissions. Keep controllers, workflow authors, admission and log infrastructure trusted. Native Kubernetes grants can expose more than the MCP projection.

## Confirmation and delivery

- No operations by default. The explicit operations profile pins the client name/version for discovery and MCP 2025-11-25 initialization. Other protocol paths stay read-only. Metadata is spoofable. Authority comes from the separately protected Ed25519 key, actual Kubernetes identity, immutable administrator profile and live RBAC. There is no in-band confirmation boolean, automatic client consent or private key in the server.
- A short-lived ticket binds the exact server-prepared proposal, identity, client, namespace, stack UID, generation, revision, resourceVersion, existing request UID if present, slot UID/version/sequence if applicable, target impact and random nonce. The server retains at most 32 tickets per process and accepts a valid signature once, within 120 seconds. Restart, expiry, revocation or changed observations invalidate submission. Never put sensitive data into overrides or the impact text. Keep impact current, including the meaning of default inputs.
- Review happens on the separate operator terminal. The reviewer parses a canonical ticket, shows the scope, issues a fresh challenge and signs only after an exact response. A signed ticket can authorize only the displayed operation. Treat it as private until consumed or expired. Test-only signing code runs in the test client. No signer is available via MCP.
- Before both preparation and delivery, the server checks API discovery and SelfSubjectReview, requires an exact principal match, performs SelfSubjectAccessReview for the specific mutation, then performs real reads. The API server authorizes every request. A run also requires OnDemand mode, a pinned target, no suspension or destroy, existing input keys and the intersection of platform and controller constraints. The supported subset consists of 1–256 character ASCII identifiers with letters, digits, underscore, period or hyphen, starting with a letter or digit. Full-match RE2, enum, length, key and aggregate limits still apply. New privileged input conventions require platform review.
- Create only an immutable named RunRequest or pinned development RetryRequest with strict field validation. A retry signs the previous attempt, origin, hashes and existing RunRequest UID where applicable. The ledger uses a separate retry key prefix. Existing names must have the same full spec. An error with uncertain delivery triggers a same-name read. The process never invents another event. A persistent exclusive-create marker stores only a digest of cluster alias, namespace and name. Keep the alias stable and share the private ledger across restarts and local instances for that scope. A marker without a recoverable record yields DeliveryUnknown, including after retention or interruption. Reconcile against audit logs before manual recovery. This is local deduplication, with no guarantee of exactly-once external effects.
- The slot JSON Patch tests slot UID, resourceVersion, stackUID and previous sequence. Only sequence changes. A lost response is ambiguous even if another writer advanced the counter. Read the same slot and receipt. Later increments can coalesce. The slot lacks atomic stack generation/revision pinning after the last read. Enable it only for a check of the stack as eventually reconciled. Use a RunRequest for a supported pinned OnDemand action. See [roadmap](../ROADMAP.md).
- The server logs tool name and result class to stderr. Kubernetes audit is authoritative for writes. Never log raw tickets, credentials or evidence. Closed-vocabulary log filtering preserves only recognized public lines and replaces the rest, including instructions, URLs and arbitrary diagnostics. A fully redacted or empty tail proves no execution outcome.

## Reading the response

The SDK supplies input and output schemas. Successful results have schema stack/v1, cluster, namespace, observedAt in UTC and data. Use the tool error indicator for InvalidInput, Forbidden, NotFound, Unsupported, Unavailable, Stale/Conflict and DeliveryUnknown. Protocol/schema errors are separate. Never automatically retry a mutation. Partial results carry explicit reasons. Absence of an optional fact, including drift, does not imply a negative finding.

Fleet counts belong to a page. Filtering follows the server-side label selector and the scan limit (50 by default, 100 maximum). Requests and history cover retained objects only. Dependencies follow same-namespace dependsOn to depth 3 by default, at most 6, 32 named reads, 64 entries per node and 128 edges. Only observed cycles are marked. The MCP call deadline is 15 seconds with four concurrent calls, an 8-second HTTP timeout, a 64 KiB input frame and 256 KiB structured result ceiling. Narrow a query when bounded reads fail.

Steps expose up to 100 current nodes. Offloaded, expired or replaced evidence is unavailable. Logs use an exact node, Workflow owner UID and a rechecked Pod UID, with 100 lines or 16 KiB maximum and 25 lines per call. Offsets refer to a moving tail. Never concatenate successive pages as an immutable transcript. Allowed artifact names are references only. A policy decision requires the reported Workflow UID to match the current identified attempt. Profiles, full reports, actors, business approval and missing historical attempts are never reconstructed.

Observe state and terminalObserved separately. On the released baseline, a blocked run needs a known sequence and recorded finish time for terminal observation. Explicit uncertainty or active execution always overrides the timestamp. A rejection before reservation can close the request without starting a Workflow. A lost binding can stay blocked without closure. Acceptance, RetryScheduled, generic waiting and a native Workflow success alone do not establish an infrastructure outcome. An old slot receipt may lack a retained matching attempt.
