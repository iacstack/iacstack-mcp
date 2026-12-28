# Policy Gate MCP development evidence

**2026-12-24 UTC.** The independent branch `feat/policy-gate-mcp` starts at main `9370e2a500063d0543a63b06beb9ff9d464b9a8a`. The initial implementation and tests are at `cc17df568d56e16116470655a39b102fe184eb9d`. An additional change verifies the public v1.2.1 binary. No Stack source, workflow, PR or deployment is required to build this module.

| Contract | Result |
| --- | --- |
| [Gate PR #14](https://github.com/iacstack/iac-policy-gate/pull/14) · `726ca866471a3e96a9ed761049dcb647236ac850` | Built from the pinned archive with Go 1.27.5 on Linux amd64. Reports `dev`. Local executable SHA-256 `bff4c373c92dcd5146667f9091c5e9e1cace36e5aa22e1366ffcea6540f1eb47`. |
| [Gate v1.2.1 official Linux amd64](https://github.com/iacstack/iac-policy-gate/releases/tag/v1.2.1) · `8f089017af714b4181af9b10e01b05e517fa3ba3` | Downloaded the public archive, checked SHA256SUMS, archive SHA-256 `bb05d164aa0ddba10ca87cf606fa5820ba69314e0a216da09549b2464de84a1b` and executable `sha256:459d3e3cd6030c8a0128a9340ce07e3ff7049c8dea3a9f1bbd92361c1ff7ebe2`. Verified CLI version v1.2.1 and identical product source, modules, test data, packs and deployment fixtures for the tested paths. |
| Earlier Gate versions | Unsupported. The session test supplied an unsupported version selector. No claim of running these binaries. |
| v1.2.0 | [Packaging stopped before publication](https://github.com/iacstack/iac-policy-gate/actions/runs/51506959540). The tag is not treated as an official downloadable binary. See the [Gate changelog](https://github.com/iacstack/iac-policy-gate/blob/8f089017af714b4181af9b10e01b05e517fa3ba3/CHANGELOG.md) and [revalidation criteria](ROADMAP.md#binary-revalidation). |

## Local results

Run the following inside `policy-gate`. The separate e2e command uses Bash, curl, GNU tar, sha256sum, Terraform 1.17.2, OpenTofu 1.13.13, Python 3 and jsonschema. It builds the original development CLI or verifies and extracts the official v1.2.1 executable, runs a fresh server over MCP 2025-11-25 stdio and checks each exported file with the checksum-pinned OASIS SARIF schema. CI installs the pinned plan generators, runs the Go race detector and repeats the real CLI suite. No plan or sidecar is uploaded.

```sh
go mod verify
go mod tidy -diff
go vet ./...
go test -count=1 ./...
go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...
bash e2e/run.sh source
bash e2e/run.sh official
```

| Suite | Pass | Fail | Skip | Evidence |
| --- | ---: | ---: | ---: | --- |
| Module unit tests | 7 | 0 | 1 | The only skip in ordinary go test was the separately gated stdio suite. Tested path boundaries, symlinks, invalid pack pins, private text filtering, process bounds, inconsistent reports and review expiry. |
| Real stdio with source CLI | 23 | 0 | 0 | 3.227 s. Direct CLI and MCP parity at the pinned Gate PR commit. |
| Real stdio with official v1.2.1 | 23 | 0 | 0 | 3.198 s. Official Go SDK 1.9.1, actual CLI and server processes, independent CLI comparison and private data markers. |
| SARIF 2.1.0 exports per CLI | 17 | 0 | 0 | Each successful evaluation case exported once. All 34 sanitized files across the two runs validated locally. A repeated export and a symlink destination were refused. |
| Stack regression | 15 | 0 | 2 | Independent archive of `5b46a93d1f807ec2f754c8e675868dbb28abbc88`. Ordinary Go tests only. The two Kind suites remained gated. |

These rows count different units and should not be added. Local module verification, gofmt, vet, ordinary tests with the race detector and govulncheck passed. Both Gate executables were also scanned in binary mode. The two CLI suites used the same local MCP binary with SHA-256 `ab803e953778b03e63cafb520e472bd39a16a587d5c21cbc178a663f9aa20c84`. This hash describes the local builds only. The installation walkthrough and the terminal client were exercised separately. A test uncovered a Go string-write fast path around the output cap. Restricting the writer to a single bounded interface fixed it and both copy paths now have regression tests.

## Scenario interpretation

- The Gate's original synthetic deployment examples returned Allow, RequireApproval and Deny, all with exit code 0. An unresolved plan triggered Deny under the enrolled policy. The same review without a deployment pair carries no deployment action.
- Common returned two findings. IAM plan review returned seven plus five unresolved observations. Combined and FSBP profiles were compared to the real CLI. An IAM identity policy matched `iam.pass-role` at statement index 0, line 4. Resource and trust documents and an unsupported statement shape exercised the separate IAM path. State-shaped JSON and duplicate IAM keys exited 2 with no decision.
- Four new plans came from local `terraform_data` only, using each engine with an accepted and a rejected input. No cloud provider, backend, apply or live IAM authorization was exercised. AWS-shaped plans and documents are synthetic.
- Withheld resource names, forged paths and unexpected fields, other-session IDs, symlink output, excess size, incorrect digests, insecure export directories, absent capabilities and attempts to execute or approve were exercised. A test marker was checked in replies, protocol errors, stderr and exported files. Free-text injection and process cancellation also have local unit coverage.
- The tests certify neither hosted code scanning nor the entire range of arbitrary custom policies, client hosts, plan versions or deployment contexts. There is no live business approval, IAM effective-permission calculation or HCL location inference. The server remains a local review tool.

See [filtered test events](evidence.txt) and the [operator guide](README.md).


## Adoption and source-provenance candidate, 2026-12-28 UTC

On a separate checkout of Stack MCP main `1fc23e4bb95b51f828ca51367da04f0e8683c5d8`, tested the Gate module only with Go 1.27.5, Linux amd64. `go test -race -mod=readonly ./...`, `go vet ./...`, `go mod verify` and `go mod tidy -diff` passed. The real `bash e2e/run.sh official` suite verified the public v1.2.1 archive and binary hashes above, ran all 23 stdio cases successfully and validated all 17 sanitized OASIS SARIF exports. Terraform 1.17.2 and OpenTofu 1.13.13 generated only disposable local terraform_data plans; no apply or AWS. New guide and summary assertions checked tool discovery, allowed input profiles, matching counts and denial of arbitrary caller arguments.

Source-map compatibility tests include synthetic adversarial cases: pinned manifest/plan/source bytes, repeated module-instance addresses, exact attribute vs resource-only evidence, stale or unapproved sources, unsupported enum, forged locations and SARIF consistency. The two previous contracts remain source-map-disabled. The independently fetched exact Gate source candidate [PR #20](https://github.com/iacstack/iac-policy-gate/pull/20) at `9bd6535843993b4db40f1f7df99339ac3bfbcf21` was compiled with Go 1.27.5 and tested using `bash e2e/run.sh source-map`: all 23 actual stdio cases passed and all 17 sanitized SARIF exports validated. The two real offlist plans (Terraform/OpenTofu) each mapped the exact resource attribute to source line 5 through the separately enrolled manifest; the other plan results stayed unmapped. The local Gate executable digest was `sha256:6d1579f2f0c748283c2a253d5af2ea3000dc52da5778abe5a70a0f9c8cc82acf`, and the tested MCP binary digest was `sha256:5682dce0ae1de1def9ce65fd747a8f6a4c0a654e11addf7a0e611c49316d9d44`. These are local development artifacts, not official release assets. Requalifying the future official released Gate CLI and new versioned MCP archive are separate required evidence. No component version or published release was changed. Suggested component-specific promotion tag is `gate-v0.2.0`, preserving the current Stack-only Latest and old joint v0.1.0; this requires a separately reviewed distribution change.


### Corrected exact upstream candidate

The earlier source pin `9bd6535843993b4db40f1f7df99339ac3bfbcf21` is superseded after independent upstream review identified sanitized address collision and deposed resource identity issues. The revised Gate PR #20 source SHA `23f70942a70ddffe8d48e02349fe9e92c943894d` was fetched, built and tested independently with the exact Development pin now in this adapter. The improved `source-map` test lane passed **25 actual stdio cases** and all **19** sanitized OASIS SARIF exports. In addition to exact mapped metadata for both engines, the Terraform partial resource-only case and OpenTofu unknown/missing metadata case emitted no location. The corrected source candidate's local Gate executable SHA-256 was `98d9d9ea07be51690a28be1f475e1c62ac12172daad5344e60e1f95d24033433`; the tested local MCP binary SHA-256 was `d3745be611f1b153da5730682f5b914fff6aee868f75c161edeb0b6e003c039b`. Go race and vet passed. CI's dedicated source-candidate lane reproduces these checks without implying official release support.
