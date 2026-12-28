# Local trust boundary

Run one stdio server per user and review scope. Use an unprivileged Linux account, a private temporary filesystem and protected binaries, profile, policy tree, input producer and export directory. The agent must have access only to the MCP tools. A process with the same OS privileges could read the source data directly. No remote endpoint, credentials, Kubernetes, shell tool, plan generator, approval operation or upload is provided. The server launches only the pinned Gate with fixed flags. Its child gets a private working directory, a nonexistent PATH, explicit locale and Go limits. No ambient cloud or Git credentials are passed. Keep network access denied at the OS or container boundary as defense in depth. The adapter is not an OS sandbox.

## Enrollment

Start with the [v1.2.1 installation](README.md#official-gate-v121). It overwrites the development placeholders in the [example template](examples/profile.json) when writing your private official profile. Manage the configuration separately from the client. Use only trusted policies and profiles. Policy code is executable and must be reviewed before enrollment. Pin the upstream source and verify each artifact independently. A digest from an untrusted author proves no authorization. The sample uses an isolated archive without Git metadata. A Git revision in the source checkout is never synthesized in a report.

| Setting | Operator responsibility |
| --- | --- |
| `contract`, `binary`, `binaryDigest` | Select a supported, verified CLI contract. The absolute path and SHA-256 identify the executable copied privately at startup. Unknown contracts or mismatched CLI versions offer only capabilities. Invalid pins or unsafe paths stop startup. |
| `inputRoot`, `inputs` | Choose an absolute root containing explicitly approved, immutable JSON inputs. Each input ID binds one regular relative path, a `kind` of `plan`, `identity`, `resource` or `trust`, and allowed profile IDs. The CLI reads a private byte-for-byte snapshot of that file. Replacing a file may change the next review. Compare the returned input digest to the independently reviewed artifact. |
| `policyRoot`, `profiles` | Set the absolute policy root. For each public alias, choose a relative YAML `config` and the actual upstream `profile`. Pin the Gate `contentDigest` and exactly the selected versioned `packs`. The YAML metadata reader resolves only selected rules, modules and support files. A mismatch before evaluation fails closed. Unversioned rules have no invented pack version. |
| `advisory` | Optional relative `path` and `digest` for a decision YAML. Recommendations are separate from deployment decisions. |
| `deployPolicy` and `deployContext` | Supply both as operator-pinned path and digest objects for plan profiles only. Never accept a caller's environment, operation, policy path or approval. |
| `publicAddresses` | Optional exact list per input of non-sensitive, public resource addresses. Omit for opaque references within each review. The synthetic standalone IAM label `iam.document` remains visible. |
| `exportRoot` | Optional absolute directory owned by this account, mode 0700. The server opens it without symlinks and keeps the directory descriptor. Exports use exclusive-create, mode 0600 and a server-generated basename. Store and delete them according to local retention policy. |

Use non-secret identifiers and filenames. Profile IDs, rule names, selected pack names, authorized addresses, content and finding digests, and mapped IAM paths are public to this session. IAM statement paths are relative to the enrolled input root and contribute to finding identity. Input paths, policy module paths and output names cannot be supplied in tool arguments. Symlinks in any component, traversal, URLs, devices, pipes and non-regular input files are refused. Keep writable outputs separate from the input and policy trees. Do not point the server at a shared or untrusted working directory.

After independent review, obtain the profile digest and pack versions from a successful Gate evaluation. Verify the exit code first. Use a private directory and a synthetic non-sensitive plan while enrolling. The following example uses the source and CLI from the [walkthrough](README.md#local-installation).

```sh
umask 077
"$lab/release/iac-policy-gate" evaluate --format json --profile basic \
  --config "$lab/source/policies/common/policy-gate.yaml" \
  --plan "$lab/source/examples/packs/review.plan.json" > "$lab/enrollment.json" &&
jq -e 'select(.evaluation_status=="completed") | .policy_source | {content_digest,packs}' "$lab/enrollment.json"
sha256sum "$lab/source/examples/deployment/deploy.rego" "$lab/source/examples/deployment/uat-apply.json"
```

Prefix each raw hex SHA-256 with `sha256:` when writing the local pin. The server verifies the Gate schema 1 content digest over the original YAML bytes and sorted relative source names and digests, including support files. It stages exactly the reviewed bytes, then checks the returned digests again. Restart after a planned policy or profile change. There is no policy fetch, registry discovery or hot reload.

## Source provenance boundary

The official v1.2.1 and original development contract do **not** support source maps. The service advertises `sourceMapSupported: false`, refuses a nonempty `inputs.<id>.sourceMap` enrollment with those contracts, and does not pass source flags. A distinct, explicitly pinned source build, `23f70942a70ddffe8d48e02349fe9e92c943894d`, is labelled `Development`; its exact locally enrolled executable digest, version and command help must match. The following shape is usable only with that qualified source candidate. It is not an installation recipe for v1.2.1 or a newly released binary.

The optional per-plan configuration is `sourceMap: {manifest: {path, digest}, files: [{path, digest}, …]}`. All paths are independently approved by the operator under the existing protected `inputRoot`; file names are normalized repo-relative `.tf` names and considered acceptable for disclosure with line numbers. The manifest must bind the exact plan byte digest and each source file byte digest. The server refuses unlisted paths, path traversal, symlinks, duplicates, digest mismatches and line numbers outside the snapshot. It stages only bounded bytes read from explicitly enrolled files and the pinned metadata into a private workspace. Limits: 256 KiB manifest, 512 entries, 64 files, 1 MiB per source and 8 MiB aggregate. Caller-driven paths, dynamic source discovery, network requests and raw source output remain forbidden.

Report and local SARIF projection validate the map digest and each exact address/attribute location against that snapshot. Only the reviewed status/kind/reason vocabulary is projected. Partial resource-only matches do not get a location; unknown evidence never gains a clickable location. Mapped metadata is an operator assertion after byte verification, not Terraform's proof that an expression caused a planned value. Original code, values, raw addresses, arbitrary messages and absolute paths are not exposed. IAM JSON mapping remains unchanged. A future publicly released contract must be separately verified by exact official executable and source pins and qualified over stdio before it is accepted. A source candidate is not eligible for publication as that official Gate release.

## Bounds and failures

- A stdio frame is limited to 64 KiB. The profile limit is 64 KiB, with at most 16 profiles and 128 enrolled inputs. The input limit is 8 MiB per evaluation. Source limits are 256 KiB per YAML config, 1 MiB per module, 4 MiB total per selected bundle and 1 MiB per additional pinned file. The executable limit is 128 MiB.
- One CLI evaluation runs at a time per server. The child timeout is 24 seconds, with a 28-second tool context. Go's memory limit for the child is a soft target of 256 MiB. Use process and storage quotas for hard limits. Only the explicit export persists. An abrupt process or machine failure may leave private temporary files. Use an isolated temporary volume with lifecycle cleanup.
- CLI stdout and the SARIF sidecar are each bounded to 4 MiB, stderr to 16 KiB. Structured MCP output is limited to 256 KiB. At most 512 failures plus unresolved observations in total are retained per review. Pages default to 20 and allow at most 50. Excessive or inconsistent reports produce a technical failure without a usable review. No partial pass is inferred.
- Each process keeps at most eight sanitized reviews for up to five minutes. IDs are random, expire on access and never resolve in another process. Private CLI output, policy text, plans, statements, condition values, arbitrary identifiers and raw error bodies are excluded from replies and logs. Only reviewed literal messages, remediation, attributes, actions and condition categories are retained. Private extensions may show only the rule, status, severity and a resource reference. A missing detail is unknown.
- `InvalidInput`, `Forbidden`, `Unsupported`, `Unavailable` and `Stale/Conflict` describe request, access, capability, resource or lifetime errors. A technical review includes the CLI exit code if observed, even if a successful process produced incompatible evidence. A deadline or process failure can have no code. Do not treat the absence of findings or of a deployment decision as approval.
- SARIF requires a real CLI sidecar from that same evaluation. The adapter verifies source, profile, input, summary, result identities, levels and locations, drops extensions and replaces raw text with safe labels. It never reconstructs HCL paths or infers IAM rights. Keep the authoritative Gate JSON in the trusted workflow when required. The sanitized sidecar is an aid to local review.

## Cadastro em português

O operador escolhe o binário e os arquivos permitidos em um ambiente que o agente não pode modificar. Confira o SHA-256 do executável e os digests do relatório da CLI. Em `profiles`, fixe o arquivo YAML relativo, o perfil real, `contentDigest` e as versões exatas de `packs`. Para decisão de implantação, cadastre os dois arquivos revisados de política e contexto com seus hashes. Não use esses campos para IAM avulso.

Em `inputs`, associe cada identificador a um JSON relativo, ao tipo e à lista de perfis autorizados. Marque como públicos apenas os endereços não sensíveis. O caminho relativo de IAM pode aparecer no relatório. Não use nomes privados. Restrinja a conta e proteja as pastas de leitura. A pasta opcional de exportação precisa ser privada e independente. Não há upload. Revise os hashes novamente após qualquer mudança e reinicie o processo. A classificação de severidade e a orientação de correção não substituem a decisão, a validação do plano ou a aprovação humana.
