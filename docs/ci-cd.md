# CI/CD and qualification runbook

Go 1.27.5, Linux amd64, Bash, Python 3.11+, Git and GNU tools. From an isolated checkout:

```sh
bash scripts/test-offline.sh
for module in stack policy-gate; do
  (cd "$module" && go mod verify && go mod tidy -diff &&
    test -z "$(gofmt -l .)" && go vet ./... &&
    go test -race -count=1 ./... && CGO_ENABLED=0 go build -mod=readonly ./cmd/... &&
    go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...)
done
```

[Stack](../.github/workflows/stack.yml), [Gate](../.github/workflows/policy-gate.yml), [Packages](../.github/workflows/release.yml) run on every PR and main push including single-module/docs changes. No ordinary build publishes or creates a cluster. Stack owns shared offline checks (including version generation checks, fixture tests and pinned actionlint v1.7.12 over every workflow); each module owns its own audit, formatting, unit/race and vet checks. Gate CI runs pinned official/source CLI parity with synthetic provider-free plans and SARIF; these upstream inputs differ and are not duplicate evidence. Package CI builds both servers and consoles once for that CI run, tests installed archives without credentials and compiles arm64 (compile-only). Do not add a second plain build of the same binaries to individual module checks. Offline fixtures cover exact main SHA, missing/stale/failed/non-push evidence, wrong/expired candidate artifacts, incomplete or mismatched drafts, archive mismatch, EKS ownership and scoped cleanup.

## Maintainer phase entry points

| Phase | Entry point and exit evidence |
| --- | --- |
| Triage / Design | Read AGENTS, architecture/security, accepted ADRs and contract backlog. Record change risk, affected tests and supported upstream pins; agree scope (G1). Documentation/process-only changes are not new releases. |
| Implement | Isolated branch, offline checks and affected module tests, PR checks; no cloud or publishing. |
| Qualify | Freeze reviewed SHA, review independently of implementation, use the matrix below. Reuse exact-SHA successful main push evidence rather than repeat offline/race/build. Add tests for new behavior and negatives to permanent suites. |
| Document | Review actual contracts, supported versions, profile/install/security guides, architecture, ADRs, qualification, release notes and examples; prove build-relevant source correspondence or requalify affected scope. |
| Publish | Prepare one official tested Actions candidate, review and record hashes (G2); then promote those bytes only, verify public release. |
| Improve | Preserve evidence of failures/retests, propose scoped changes to process and acceptance criteria, merge only after human review (G3). |

Record original failures, exact source and upstream pins, workflow IDs, test names, outcomes, cleanup and limitations. Do not count a skipped or unrun test as PASS. For lightweight docs/process changes, run the ordinary three CI checks and focused guard fixtures only; no full Kind/EKS or release. For a new joint release, retain both module checks, package smoke/compile checks and one released Kind qualification; EKS only if changed Stack behavior requires real EKS/IAM/network proof, separately authorized. Candidate/released lanes or upstream pins cannot substitute for each other. A change to code, workflow, dependency, pin, fixture or package input invalidates affected evidence; a different candidate artifact needs a new G2. Correct harness failures without changing assertions and rerun affected proof; actual product bugs return to implementation. No manual rerun simply to get another green result.

## Stack qualification

For the Stack 0.2.0 candidate, a mixed-version PR runs the component identity and joint-package refusal tests, installs the Stack development archive and exercises its console with the independently verified v0.8.5 plugin. Gate checks remain independent. Joint packaging, main staging and publication stay closed for divergent versions. No development archive is promotable. For the local-only `release085` Kind lane see [candidate qualification](qualification-085.md). The manual workflow below keeps its historical lanes.

Manual [Kind workflow](../.github/workflows/stack-kind.yml) takes exact reviewed source SHA and explicit lane released, candidate or candidate-day2. The released lane on main first requires successful Stack push checks for this SHA and reuses their offline/race results; only the live Kind cases run. Development candidate lanes still check offline and race independently. Candidate lanes are historical development fixtures only. Local with Kind v0.31.0, kubectl v1.35.0, Helm v3.19.0 and private Docker:

```sh
(cd stack && bash e2e/kind.sh released)
(cd stack && bash e2e/kind.sh candidate) # separately requested development evidence
```

[Original evidence](qualification.md), [retry development](retry-development.md) and [joint qualification](../QUALIFICATION.md) define cases. Exercise scoped API access, pagination/dependencies, exact evidence UID, read-only/denials, independently signed test requests, replay and permission revocation, terminal observation. Do not repeat full controller matrix or load. Released live Day-2 example emits no policy report/approval; positive live policy/approval is a qualification gap, not evidence from synthetic status. Test signatures do not establish human consent. Add live proof with actual bound result only when a reproducible released contract exists. Controller v0.6.0 is now published, but MCP support is not implied by its availability: qualify the exact official Controller/CLI/CRD/runner inputs in a separately approved change before claiming v0.6 compatibility.

Reserve unique cluster/image scope before creation; independently clean even partial setup and verify absence. An incomplete cleanup fails qualification. Keep sanitized logs, source/upstream SHA, lane, run ID, actual per-case outcome and original failures. Inspect harness/environment/contract cause before selective retest, repeat affected behavior and baseline on the final SHA; do not lower acceptance criteria. EKS is optional Stack-only [separate session](eks-lab.md), not a duplicate controller regression. Authorized down never depends on passing unrelated offline tests; preserve all session/identity/cleanup guards.

## Policy Gate qualification

[Gate qualification](../policy-gate/qualification.md) gives prerequisites and official/source e2e commands. Real stdio parity covers Allow/RequireApproval/Deny, technical failures, IAM, plans, findings, isolation and SARIF. Recheck official CLI/checksums and matching packs for every new version. No K8s/EKS.

## Release acceptance — one official path

[RELEASE](../RELEASE.md) and [build controls](../scripts/README.md) cover installation. VERSION and generated constants are authoritative; update on a newly approved product release only. Keep both modules' qualification separate even though their archives share a release tag. [ADR 0007](adr/0007-single-candidate-promotion.md) records the promotion decision.

1. Integrate the reviewed candidate; require all three successful main **push** checks (Stack, Policy Gate MCP, MCP packages) on that SHA. Run exactly one manual released Kind lane at this SHA. Manual or candidate-lane results do not replace main push or released-lane evidence. If main advances, freeze and review the new SHA, reusing only evidence explicitly permitted by policy.
2. The main package job builds the two archives from tracked source, verifies module/third-party notices, tests actual installed consoles and archive contents, and compiles arm64. For an unreleased VERSION it uploads an immutable Actions candidate named `mcp-linux-amd64-<full SHA>-<run attempt>` retained for 7 days. No release/tag is created. Already-published versions do package CI only. This public-source, non-secret temporary workflow artifact is not a public release; never include customer files, credentials, logs or private policy inputs. If the candidate is missing or expired, request one manual staging run of MCP packages (`publish=false`, reviewed_sha=exact main SHA), after confirming a new payload and new G2 will be needed. Do not stage again while the original artifact is valid.
3. Publish agent downloads the exact artifact and reviews BUILD, both licenses/notices, internal and archive checksums, installed smoke and qualification receipts. Record reviewed source SHA, candidate run ID/attempt, immutable artifact ID, artifact SHA-256 from the run, SHA-256 of SHA256SUMS, per-archive digests and the qualifying Kind run ID. Staging and inspection do not grant permission to publish. Obtain the maintainer's explicit G2 covering that exact artifact and scope. A locally built candidate or a re-created artifact is not the release source.
4. Only after G2, authorized maintainer invokes the **same** `MCP packages` workflow from main with `publish=true`, `reviewed_sha`, `candidate_run`, `candidate_artifact_id`, `qualification_run`, and `approved_checksums_sha256`. The release job skips build and smoke; it verifies the chosen successful main run, same repo/SHA/attempt and immutable artifact ID, downloads its exact archives, checks prior evidence and approved manifest, validates the three files, creates or safely resumes only a matching draft, byte-compares all uploaded assets, rechecks main/tag and promotes to Latest. Uses only workflow token with scoped permissions. No local build, personal token or new tag on process-only work.

   ```sh
   # Example placeholders; do not dispatch until the exact G2 is recorded.
   gh workflow run release.yml --ref main -f publish=true \
     -f reviewed_sha=REVIEWED_SHA -f candidate_run=PACKAGE_RUN_ID \
     -f candidate_artifact_id=ARTIFACT_ID -f qualification_run=KIND_RUN_ID \
     -f approved_checksums_sha256=MANIFEST_SHA256
   ```

5. If publishing fails, inspect the exact stage. With unchanged SHA, approval, artifact and successful evidence, resume the same operation on the same draft; it compares existing assets first, uploads only missing ones, and refuses unexpected assets or byte differences. Never overwrite, delete or force a tag/release to recover. If the artifact expired or changed, stage a new candidate once and obtain new G2. If the release already became Latest, verify existing assets instead of re-running publication. An incomplete/unsafe draft blocks until reviewed.
6. Verify anonymous release downloads, SHA256SUMS and both archives against G2, tag target, Latest, and extracted BUILD. Record release URL and results. Roll back consumers to verified previously installed archives with matching profiles and upstream pins; do not retag.

The exact-candidate gate is intentionally strict even with a shared repository. Source and runtime compatibility remain per product; local package scripts are only for development or independently reproducing evidence, never the publisher.
