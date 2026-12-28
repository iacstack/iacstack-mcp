# Stack MCP 0.2.0 · local qualification

Retain the [v0.1.0 record](../QUALIFICATION.md) independently. This local record does not grant G2 or establish cloud support. See [usage in EN and PT-BR](adoption-085.md) and [adoption scope](../ROADMAP.md).

## Revisions and compatibility

| Material | Pin and interpretation |
| --- | --- |
| Main / inherited development | `0cb3b0884b1657a7b64ec27b759898b1fdac8eb2` / `5a0575b378bbfe51901a3e8674a960b3f0e4fee7`. Both are ancestors. |
| Design / implementation | `1f632b022b4a736d37fc40cabcdb8df546a8787e` / `7de2f4beeb68cf229cc1298cb5abb9c765ecd626`. Review design [here](design/stack-adoption-085.md). |
| Initial Stack code and test harness | `6bbfa16e594200565a66b53a79f86a5cb1a01084`. The first matrix below refers to this revision. Runner enrollment was added separately. |
| [Controller v0.8.5](https://github.com/iacstack/iac-stack-controller/releases/tag/v0.8.5) | `3234ab12ce710f58af09a306e59cb2697152bfac`. The profile is selected explicitly. Tests run against released images and chart. |
| Controller v0.5.0 | Historical [qualification](qualification.md) and default compatible baseline. Delegated retry, isolated check writer, public data and native profile disabled. No fresh legacy cluster run in this cycle. |
| Older development pins | [Prior retry evidence](retry-development.md) only. An inherited conformance fixture is a test input. No runtime evidence is inferred from it. |
| Other releases | Unqualified. No automatic version negotiation, forward support or capability grant. |
| Gate | Policy Gate MCP and repository version remain 0.1.0. The workflow generator's policy preset refers to Gate v1.2.1. No Gate evaluation is asserted here. |
| Host | Linux amd64, Go 1.27.5, official MCP Go SDK v1.9.1, stdio 2025-11-25, Kind v0.31.0, node v1.35.0, Argo chart 2.0.20, Tekton Pipelines v1.18.0. |

### Verified inputs

```text
kubectl-iacstack Linux amd64 ZIP    051f19b179a7aa38467c337acd3d82ee854a87522137b72d95b588b3985e334f
kubectl-iacstack extracted          b1fefa62b876451db951fb86e6a243cc694c6d33aa192bed608f1ba051bb0b7d
Controller chart OCI                947da99b840222c59f6d3004ccea155224d11525458e046eee670fa6af04de23
Controller chart TGZ                3fea921dc5ae4d7eab8423a89e1e75b61c7bb608c0562e295aee580221e89864
Controller image                    727441c925c7c8a6c0b2adb2643c34f81769977e02cadc29d316f88b561f92e5
OpenTofu runner base                f4659b9658e9df58b333130a25ef4a8676ebf6aa68c7784d295dec7c3d95c031
Seven chart CRDs in filename order  4e3662d9d5b7949869375ac4f1a28b97d31cdca8288e83b5346d3de891e8c2cf
Argo chart                          df3d4983a9718ab439da50073069fc952ab355a753e74888b6c5137b2e22ebf5
Tekton manifest                     029c8400e42d0fcd4fc669140d382af1f1d8ae86202b710d6197ae22bd48be5f
```

## Initial results · 2026-12-27 UTC

The rows count different units. The Kind tests skipped in the standalone race run were explicitly selected in the real lab. Subtests and deliberate negative outcomes are included in their parent rows.

| Scope | PASS | FAIL | SKIP | Evidence |
| --- | ---: | ---: | ---: | --- |
| Go race, top-level tests | 32 | 0 | 3 | 30 internal, console and interactive confirmation. Three Kind tests gated on lab environment variables. |
| Offline Python guards | 14 | 0 | 0 | 5 simulated session safeguards, 7 release guards and 2 component version checks. Scoped shell cleanup fixture passed separately. |
| SDK console and official CLI | 6 | 0 | 0 | Argo and Tekton each exercised Terraform manual approval, OpenTofu policy preset and OpenTofu direct preset. All three files and both proofs matched. |
| Strict server dry-run | 13 | 0 | 0 | 6 definitions, 6 CLI example intents and 1 typed dependency intent. |
| Release Kind suite | 3 | 0 | 0 | `TestKind` 109.17 s, `TestRelease085` 18.11 s and `TestRetryKind` 67.35 s. Fresh cluster, 194.629 s for the Go suite. |

The exact frozen server SHA-256 was `e8ad98138a232c5784ac289e3a552ff4285ec4f6f9b55de0c34356e9977315c4`. The confirmation binary was `3edc9ef96fbd5d0e97458fe03c45dd6b8c3ab45fafa2893d1e75ce820b523fdd`. Module verification, tidy diff, formatting, vet and actionlint passed. The isolated Kind resources, image and working directory were removed. CI and development-archive results are tracked on the review commit.

- **TestKind** — held dependency chain, partial visibility, paging, client mismatch, denied calls, immutable OnDemand events and a single reconcile increment. Verified steps, artifact metadata and logs RBAC. Compared status with the released runner CLI. The deliberate failed verification ended Blocked with confirmed closure. Revoking create after signing prevented delivery.
- **TestRelease085** — confirmed plan failure on both engines, native steps, redacted log tails, stale workflow rejection and unknown policy. The successful public fixture returned only the enrolled output and execution metadata. One isolated CheckRequest reached Succeeded / NoChanges with confirmed closure. Nonce reuse and attempted check overrides were denied.
- **TestRetryKind** — Continuous and original RunRequest failures both advanced from attempt 0 to 1 and sequence 1 to 2 with new workflow UIDs. Independent competing signatures resolved to one retry identity per failure. Wrong actor UID, reader access to writes, stale execution and post-signature revocation were denied. The original failed RunRequest remained unchanged.

### What the proofs mean

The [offline client cases](../stack/e2e/offline085.py) compare the generated workflow, example stack and lock against a separate public CLI call. The existing-file path rechecks the bytes after validation. Missing or incorrect plugin, mismatched selection, symlink, invalid YAML, undeclared dependency, incompatible flags and feedback cancellation are separate negative assertions. An environment sentinel and a document sentinel must stay out of the returned data and console logs.

The Kind suite uses immutable public examples and locally built test helpers. Day-two actions affect only test ConfigMaps. Network → EC2 → Ansible is a Kubernetes dependency graph with a suspended root, without infrastructure. The two native negative fixtures deliberately fail in plan. The Argo public example emits fixed synthetic output values via the released runner. The isolated checker verifies the exact synthetic target and returns a fixed observation without a Kubernetes token. The real controller owns lifecycle, receipt and closure. Separate test keys simulate detached consent. The terminal challenge is tested independently. No human approval of infrastructure or third-party AI client is implied.

## Reproduction

Use a private Linux checkout, empty local Docker configuration, adequate resources, no cloud credentials and the [documented local build](adoption-085.md). Run only the explicit Kind lane when a new local cluster is intended. The script selects its own name and kubeconfig and removes only that lab. Public artifact downloads require network access. Unit and guarded fixtures require no cluster.

```sh
bash scripts/test-offline.sh
python3 -B -m unittest discover -s scripts -p 'test_component_versions.py'
(cd stack && go mod verify && go mod tidy -diff && go vet ./... && go test -race -count=1 ./...)
bash stack/e2e/kind.sh release085
```

For a clean checkout, verify the Stack distribution format separately. This local archive is never promoted.

```sh
out=$(mktemp -d)
bash stack/e2e/plugin085.sh "$out/plugin"
bash scripts/package.sh "$out/dist" --release-stack
python3 -B scripts/smoke_stack_local.py "$out/dist" "$out/plugin/kubectl-iacstack" --release-stack
```

## Installed package and generated recipes

Runner registration landed at `30f6516f492a9f22280389d27e78a79e252f3d81`. The installed Linux amd64 archive at `054fafa657a4ab2538a29f78b3fcde1e905d6f0b` had SHA-256 `a242dba1061355b27394d08a663edc2036a847e9925f673e24117c8d6560effe`. This is a local input to the [manual lab](runner-020.md), separate from any staged Actions artifact.

```text
iacstack-mcp     d276c63ee083d0304629347ffea25d5b40b615674761aa139b08e0051bb8352b
stack-console    3bb05042edfdcf00e6924f1169b3a1eeae5b4e84c3e2efef6730e39531137258
iacstack-confirm 142664c6c1869d982e5a3769c0b760b77e0e5b0565929840a55abc59e8d10106
Argo YAML        822e50fbe445a9d4dd6f4640ae177ab4cc9332a4555402c8ca0d31ea15a48121
Tekton YAML      aaaf71fa5015a0d5f64d99fb1b4e80f657eb30f8dd6a91c42b533bc47885f368
```

- **PASS** — first use without kubeconfig, SDK discovery, guides, both manual recipes, enrolled workflow validation and CLI comparison. Offline parity covers six combinations with non-runnable test pins. Missing or mismatched enrollment and undeclared policy tooling were refused.
- **PASS** — a separate Kind lab ran the installed SDK console with node-local image digests. Argo/Terraform 1.17.2 and Tekton/OpenTofu 1.13.11 each matched all three CLI files byte for byte. Each MCP intent matched the CLI example spec under a distinct lab name. The operator registered the two definitions and submitted one named OnDemand request per engine through the public CLI. The read-only MCP verified both request and stack UIDs. The official plugin retrieved both matching review digests with one local create, no changes or deletes.
- **Expired as expected** — both first requests initially reported `Waiting`, `Pending`, `Active`, `terminalObserved=false`. Both closed `Blocked` / `Expired` / `Confirmed` without a decision or claim. No authorization was carried forward.

### Human-reviewed local execution · 2026-12-28 UTC

Installed [04f277f](https://github.com/iacstack/iacstack-mcp/commit/04f277fc65a8d7943be35230460774a5b50e9938) from a local archive (SHA-256 `c9dee4031c1bc0d96eaad8482761b6832cface374471c21faa022a643a4760eb`). The three binary hashes above also matched [package CI](https://github.com/iacstack/iacstack-mcp/actions/runs/52169868155). The installed console regenerated both recipes and intents. All references matched the registered definitions, including Tekton's normalized two-hour timeout. The operator submitted two new named requests after confirmed expiry. Each preview covered one [local terraform_data resource](https://github.com/iacstack/iac-stack-controller/blob/e7b043f9cbbd92a2d88d1b25901447b2cc907b78/examples/orchestration/v1/workflow/module/main.tf) with zero changes or deletes.

The maintainer approved both specific new plan IDs. The lab operator rechecked the IDs, request and workflow UIDs, preview SHA-256, intent and expiry before recording each decision through the official plugin outside MCP. An initial Argo invocation without the active TLS tunnel failed before creating any record. Rechecking absence of a decision and then using the authenticated tunnel resolved it. Each engine recorded one approval and one matching technical claim. The installed read-only MCP and CLI agreed on the result.

| Engine and tool | Sequence / attempt | Decision UTC | Native apply UTC | Controller end UTC | Result |
| --- | --- | --- | --- | --- | --- |
| Argo / Terraform 1.17.2 | 2 / 0 | 00:58:58 | 00:59:28, Pod succeeded | 00:59:30 | PASS |
| Tekton / OpenTofu 1.13.11 | 2 / 0 | 00:58:41 | 00:58:50, TaskRun succeeded, exit 0 | 00:58:51 | PASS |

**2 passed, 0 failed, 0 skipped** in the reviewed round. Both native executions succeeded. Both requests returned `Succeeded` / `Verified`, `closure=Confirmed` and `terminalObserved=true`. Verified removal of the dedicated Kind cluster, node and three lab image tags. Only public examples and sanitized evidence were inspected. No external infrastructure, state inspection or image publication.

## Remaining qualification limits

- **Bounded execution evidence** — only the two manual lab pairings above use generated recipes with compatible extensions. No automatic Ansible or script generation, policy runtime, direct preset execution, external provider or remote backend was tested. Other users must supply and verify their own runner.
- **Unverified combinations** — typed native overrides, elapsed drift windows, missing execution closure, scheduling, stale data and negative review binding have deterministic tests. They have no complete live cross-engine matrix here. Tekton check, Tekton retry and Continuous run overrides are outside the live evidence. Keep unqualified target grants off.
- **Data and identity** — the MCP cannot attest a remote deployment or infer who won a coalesced slot update. Publication may be withheld after a generation change. No private project, unbounded history or automatic feedback handling.

**PT-BR** — Os testes iniciais de operações usam assinaturas de teste. No ensaio de adoção, os dois primeiros planos expiraram sem decisão. O mantenedor aprovou os dois novos IDs após revisar o escopo local. O operador registrou cada decisão no CLI oficial. Argo/Terraform e Tekton/OpenTofu concluíram a execução e a verificação em Kind. O MCP instalado acompanhou os pedidos em modo de leitura. A limpeza do cluster e das três imagens locais foi confirmada. Os resultados não demonstram provisionamento em nuvem.
