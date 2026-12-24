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

[Stack](../.github/workflows/stack.yml), [Gate](../.github/workflows/policy-gate.yml), [Packages](../.github/workflows/release.yml) run on every PR and main push including single-module/docs changes. No ordinary build publishes or creates a cluster. Gate CI also runs pinned official/source CLI parity with synthetic provider-free plans and SARIF; Package CI tests installed archives without credentials and compiles arm64 (compile-only). The Stack verify job also runs pinned actionlint v1.7.12 over every workflow, including manual-only workflows, without dispatching them; shell fixture syntax is checked separately. Offline fixtures cover exact main SHA, missing/stale/failed/non-push evidence, archive mismatch, EKS ownership and scoped cleanup.

## Stack qualification

Manual [Kind workflow](../.github/workflows/stack-kind.yml) takes exact reviewed source SHA and explicit lane released, candidate or candidate-day2. Candidate lanes are historical development fixtures only. Local with Kind v0.31.0, kubectl v1.35.0, Helm v3.19.0 and private Docker:

```sh
(cd stack && bash e2e/kind.sh released)
(cd stack && bash e2e/kind.sh candidate) # separately requested development evidence
```

[Original evidence](qualification.md), [retry development](retry-development.md) and [joint qualification](../QUALIFICATION.md) define cases. Exercise scoped API access, pagination/dependencies, exact evidence UID, read-only/denials, independently signed test requests, replay and permission revocation, terminal observation. Do not repeat full controller matrix or load. Released live Day-2 example emits no policy report/approval; positive live policy/approval is a qualification gap, not evidence from synthetic status. Test signatures do not establish human consent. Add live proof with actual bound result only when a reproducible released contract exists. Controller v0.6 compatibility remains blocked until official release.

Reserve unique cluster/image scope before creation; independently clean even partial setup and verify absence. An incomplete cleanup fails qualification. Keep sanitized logs, source/upstream SHA, lane, run ID, actual per-case outcome and original failures. Inspect harness/environment/contract cause before selective retest, repeat affected behavior and baseline on the final SHA; do not lower acceptance criteria. EKS is optional Stack-only [separate session](eks-lab.md), not a duplicate controller regression.

## Policy Gate qualification

[Gate qualification](../policy-gate/qualification.md) gives prerequisites and official/source e2e commands. Real stdio parity covers Allow/RequireApproval/Deny, technical failures, IAM, plans, findings, isolation and SARIF. Recheck official CLI/checksums and matching packs for every new version. No K8s/EKS.

## Release acceptance

[RELEASE](../RELEASE.md) and [build controls](../scripts/README.md) cover installation. VERSION and generated constants are authoritative; run scripts/version.sh generate only for an approved new release, update version-specific release notes and qualification. Current published version unchanged. For a future release, stage via manual package dispatch (publish=false, exact main SHA); download artifact, inspect BUILD, notices, smoke and SHA256SUMS. Record SHA-256 of that manifest. Run manual released Kind lane on exact main SHA, plus the three successful main push checks; do not use manual workflows as substitute for a missing push run. Upstream contract changes require affected compatibility proof independently.

Separate human authorization is required for exact SHA, evidence and staged hashes before dispatch with publish=true, reviewed_sha, qualification_run and approved_checksums_sha256. Workflow compares approved checksums, verifies draft asset bytes and never overwrites tags. A differing rebuild requires review, not removing hashes. Roll back to verified previously installed archives with their matching profiles and upstream pins. Verify tag, Latest, checksums and installed consoles after authorized publish.
