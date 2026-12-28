# Contract follow-up for David

The Gate and Stack projects remain independent. These proposals document possible public API improvements. No change to another product is included here.

## Adoption and source-provenance integration

The candidate adds two local read-only entry points, `review_input` and `summarize_review`. The operator still owns file enrollment and policy selection. Guide output discloses only accepted aliases and reviewed catalog data, while summary counts distinguish failed and indeterminate observations and mapped, partial and unmapped findings.

Strict source-map snapshot and projection checks were implemented and exercised with the exact Gate source candidate `23f70942a70ddffe8d48e02349fe9e92c943894d` (Development only): plan and metadata digests, explicit source file enrollment, bounded private staging, verified location and SARIF consistency. Existing pinned Gate v1.2.1 and historical development contracts cannot enable the optional feature. The new source pin supports the feature after local enrollment; the separately released official binary and upstream report/sidecar must be requalified before public release support. Do not claim Terraform-derived origin or publish unverified location information. No additional pack, configuration policy automation or cloud operations are included.

## Attested capabilities and profile discovery

**Problem and evidence.** The [pinned command](https://github.com/iacstack/iac-policy-gate/blob/726ca866471a3e96a9ed761049dcb647236ac850/internal/gate/cli.go) has a usage summary and schema 1 reports. Source builds can report only `dev`. There is no machine-readable discovery command for features or a selected profile's rules without an evaluation. A valid CLI version alone cannot bind source contents.

**Value and proposal.** Consider optional JSON capability and catalog commands exposing the build revision, schema, formats, document kinds, selected rules, pack versions and source digest. A client could verify a deployment and explain coverage without staging any plan.

**Alternative, risk and compatibility.** This adapter pins the executable and contract, checks help, reads authorized YAML metadata and verifies the digest against the CLI output. Incorrect assumptions could expose unavailable tools or a stale profile. Keep any future query additive, offline and limited to the selected bundle. Do not include parameters or absolute paths.

## Public-safe finding vocabulary

**Problem and evidence.** [Finding text and report properties](https://github.com/iacstack/iac-policy-gate/blob/726ca866471a3e96a9ed761049dcb647236ac850/docs/feedback-and-packs.md) can include input-derived addresses, URI and private remediation. Arbitrary text can disclose data or contain instructions. A CLI SARIF sidecar can carry the same values.

**Value and proposal.** Evaluate optional stable reason and remediation codes and sensitivity metadata. They would enable safe, localizable explanations without relaying untrusted messages.

**Alternative, risk and compatibility.** For now, retain reviewed text only, use opaque resource references for unapproved addresses, and verify and sanitize the real sidecar. Unknown wording loses detail. Keep code fields additive to schema 1, preserve the original JSON, and avoid treating a missing mapping or unclassified IAM statement as proof of safety.

## Binary revalidation

A Git tag or draft alone does not establish a downloadable release. Compare the exact release source, public checksums, CLI version, profile digests and schema before changing the version allowlist. Repeat plan and IAM parity, all three deployment actions, denial and technical failures, SARIF schema validation and data isolation using the verified official binary. Preserve the tested source candidate as a separate evidence row. Do not substitute a locally stamped binary or publish the MCP automatically.
