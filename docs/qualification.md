# Stack V1 qualification record

**Scope** — Independent local server, Linux/amd64, stdio, no registry publication. This is a V1 release candidate. Review the whole series before distributing it. [Contract backlog](../ROADMAP.md) · [Local setup](local.md)

## Reproduce

From the stack directory use Go 1.27.5, Docker on a local Unix socket, Kind v0.31.0, kubectl v1.35.0 (Linux static binary), Helm v3.19.0, curl, Bash, sha256sum and internet access to the published dependencies. Run in a private checkout. The lab temporarily writes isolated credentials in an ignored private working directory. It needs no ambient cluster access.

```sh
go mod verify
go mod tidy -diff
go vet ./...
go test -count=1 ./...
go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...
bash e2e/kind.sh
```

CI verifies formatting, modules, vet, race tests, build and vulnerability scan. Ordinary go test skips the separate Kind suite. The Kind script creates a fresh, uniquely named cluster and an explicit kubeconfig, installs Argo Workflows chart 2.0.20 with its web server disabled, checks release digests and runs the official Day-2 recipe. It only removes its own cluster, temporary directory and local helper image. No AWS credentials, EKS, incoming server endpoint, GitOps sync, approval action, or real infrastructure provider is needed.

The [v0.5.0 release](https://github.com/iacstack/iac-stack-controller/releases/tag/v0.5.0) was consumed as published. Source commit 441065d5efef9e6b9236f6c97954dec6258b4d0a supplied the [Day-2 example](https://github.com/iacstack/iac-stack-controller/tree/441065d5efef9e6b9236f6c97954dec6258b4d0a/examples/day2-ondemand). The helper image uses the published OpenTofu runner plus kubectl solely for that example. The CLI for parity checks comes from the same runner. It is not bundled with MCP.

| Artifact | SHA-256 verified during installation |
| --- | --- |
| OCI chart 0.5.0 | `2efacf12becb21fa56917b9993ed7462dc01453c881211bd3ef8eba0bdd4ff7d` |
| Controller v0.5.0 | `aa233d5644b4127e0ab9e7256a67f01981cb21dcbf05fcb8734086350be1f84e` |
| Runner OpenTofu v0.5.0 | `f59b964617e1a3fa7fab1f2b8647963e02306befbf624f54847bc8cfaf8543a5` |

## Original qualification on 2026-12-24 UTC

This historical record covers the v0.5.0 baseline at MCP `a9a918558beda7dbefe7ea59087cf5b921741737`. See the [additional development matrix and joint readiness checks](retry-development.md) for the subsequent compatibility run and the pinned retry tests.

The fresh full-script run of TestKind passed in **119.99 s** (test time, excluding bootstrap). The client used github.com/modelcontextprotocol/go-sdk v1.9.1 with CommandTransport and MCP 2025-11-25 against the compiled process. client-go v0.35.12 accessed the Kubernetes v1.35.0 API. Two restricted service accounts were exercised across graph and day2-operations. The included stack-console also discovered 11 diagnostic tools and read a restricted graph over stdio.

| Scenario | Evidence and outcome |
| --- | --- |
| Network → EC2 → Ansible | Real Stack resources and controller conditions. Network was suspended, EC2 and Ansible reported DependencyBlocked. The full graph had three nodes and two edges. Restricted view had two nodes, one edge, Forbidden and no Network name. No EC2 instance or Ansible playbook was run. |
| Fleet and status | Two pages of 2 and 1. CLI comparison checked state, condition, reason, generation freshness, drift field presence/value and slot state before and after requests. |
| Guardrails | Unknown client lacked submit tools. Unknown tool, injected namespace, direct confirmation boolean, forged signature, replay, disallowed field/target and stale slot were refused. Changing payload under an existing name conflicted. |
| Install event | Accepted → Running → Succeeded. A same-spec submission returned Existing. The authorized Day-2 workflow updated a local ConfigMap. The preliminary run independently checked the target marker and Verified reason. |
| Evidence | Read current steps against the concrete Workflow UID, selected an exact successful Pod, inspected artifact names and called logs. A second identity without pods/log was denied. The old attempt was rejected after the stack advanced. Day-2 published no review artifact or policy decision. |
| Reconcile and verify | One increment of a pre-seeded slot reached Succeeded. A second individual request verified the base target. Two individual records and the same stack UID and generation were observed before the negative case. |
| Negative verification | The missing installation on local-b produced Blocked / InvalidExecutionContract with recorded finish. The earlier investigation found a native Workflow failure and this different public request outcome. The final run verified the request projection and CLI parity. |
| Live permission revocation | After preparation and test signing, the fixture removed the test create RoleBinding. Submission was refused, the proposed record was absent and exactly three prior requests remained. |
| Safety and cleanup | No direct stack patch, generic mutation, approval or retry tool. Only the lab harness seeded resources and revoked its test binding. The disposable cluster and unique helper image were removed. |

## Separate contract tests and limits

The Go tests simulate TLS Kubernetes responses for policy UID binding, managed approval, unknown drift, 100 objects in one list call, a cycle, missing dependencies, blocked closure with and without finish time, expired/stale status, an incompatible API, unavailable server, timeout, sanitization, hostile instructions, artifact allowlisting, stale revisions, lost write responses and name collisions after deletion. The reviewer test checks a fresh interactive challenge, canned-answer rejection and signature verification. The Kind test signs with a test-only key. No live human approval or production signing ceremony was performed.

The installed example has a technical authorization/claim flow, no business approval step and no actual Terraform/OpenTofu plan. Real Policy Gate evaluation, drift remediation, delegated retry, archived Workflow retrieval, token rotation, multi-host ledgers, production deployment and cloud behavior are outside these results. No client-specific consent UI or protocol beyond the documented combination is certified for writes.
