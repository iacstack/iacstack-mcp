# Policy Gate MCP development evidence

**2026-12-24 UTC.** The independent branch `feat/policy-gate-mcp` starts at main `9370e2a500063d0543a63b06beb9ff9d464b9a8a`. The initial implementation and tests are at [cc17df5](https://github.com/iacstack/iacstack-mcp/commit/cc17df568d56e16116470655a39b102fe184eb9d). No Stack source, workflow, PR or deployment is required to build this module.

| Contract | Result |
| --- | --- |
| [Gate PR #14](https://github.com/iacstack/iac-policy-gate/pull/14) · `726ca866471a3e96a9ed761049dcb647236ac850` | Built from the pinned archive with Go 1.27.5 on Linux amd64. Reports `dev`. Local executable SHA-256 `bff4c373c92dcd5146667f9091c5e9e1cace36e5aa22e1366ffcea6540f1eb47`. |
| Earlier Gate versions | Unsupported. The session test supplied an unsupported version selector. No claim of running these binaries. |
| v1.2.0 | [Packaging stopped before publication](https://github.com/iacstack/iac-policy-gate/actions/runs/51506959540). The tag is not treated as an official downloadable binary. See the [Gate changelog](https://github.com/iacstack/iac-policy-gate/blob/8f089017af714b4181af9b10e01b05e517fa3ba3/CHANGELOG.md) and [revalidation criteria](ROADMAP.md#binary-revalidation). |

## Local results

Run the following inside `policy-gate`. The separate e2e command uses Bash, curl, GNU tar, sha256sum, Terraform 1.17.2, OpenTofu 1.13.13, Python 3 and jsonschema. It builds the external CLI from a pinned source archive, runs a fresh server over MCP 2025-11-25 stdio and checks each exported file with the checksum-pinned OASIS SARIF schema. CI installs the pinned plan generators, runs the Go race detector and repeats the real CLI suite. No plan or sidecar is uploaded.

```sh
go mod verify
go mod tidy -diff
go vet ./...
go test -count=1 ./...
go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...
bash e2e/run.sh
```

| Suite | Pass | Fail | Skip | Evidence |
| --- | ---: | ---: | ---: | --- |
| Module unit tests | 7 | 0 | 1 | The only skip in ordinary go test was the separately gated stdio suite. Tested path boundaries, symlinks, invalid pack pins, private text filtering, process bounds, inconsistent reports and review expiry. |
| Real stdio subtests | 23 | 0 | 0 | Official Go SDK 1.9.1, actual CLI and server processes, independent CLI comparison and private data markers. |
| SARIF 2.1.0 export | 17 | 0 | 0 | Each successful evaluation case exported once. All 17 sanitized files validated locally. A repeated export and a symlink destination were refused. |
| Stack regression | 15 | 0 | 2 | Independent archive of `5b46a93d1f807ec2f754c8e675868dbb28abbc88`. Ordinary Go tests only. The two Kind suites remained gated. |

These rows count different units and should not be added. Local module verification, gofmt, vet and govulncheck passed. The pinned source-built CLI was also scanned in binary mode. The installation walkthrough and the terminal client were exercised separately. A test uncovered a Go string-write fast path around the output cap. Restricting the writer to a single bounded interface fixed it and both copy paths now have regression tests.

## Scenario interpretation

- The Gate's original synthetic deployment examples returned Allow, RequireApproval and Deny, all with exit code 0. An unresolved plan triggered Deny under the enrolled policy. The same review without a deployment pair carries no deployment action.
- Common returned two findings. IAM plan review returned seven plus five unresolved observations. Combined and FSBP profiles were compared to the real CLI. An IAM identity policy matched `iam.pass-role` at statement index 0, line 4. Resource and trust documents and an unsupported statement shape exercised the separate IAM path. State-shaped JSON and duplicate IAM keys exited 2 with no decision.
- Four new plans came from local `terraform_data` only, using each engine with an accepted and a rejected input. No cloud provider, backend, apply or live IAM authorization was exercised. AWS-shaped plans and documents are synthetic.
- Withheld resource names, forged paths and unexpected fields, other-session IDs, symlink output, excess size, incorrect digests, insecure export directories, absent capabilities and attempts to execute or approve were exercised. A test marker was checked in replies, protocol errors, stderr and exported files. Free-text injection and process cancellation also have local unit coverage.
- The tests certify neither hosted code scanning nor the entire range of arbitrary custom policies, client hosts, plan versions or deployment contexts. There is no live business approval, IAM effective-permission calculation or HCL location inference. The server remains a local review tool.

See [filtered test events](evidence.txt) and the [operator guide](README.md).
