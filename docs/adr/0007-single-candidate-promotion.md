# ADR 0007 — Promote one immutable Actions candidate without rebuilding

- Status: Accepted
- Recorded (UTC): 2026-12-24
- Products: IaC Stack MCP / IaC Policy Gate MCP
- Extends [ADR 0006](0006-release-evidence.md); supersedes only its previous staged checksum/rebuild operational mechanism, not independent qualification or distribution boundaries.

## Context and decision

Previously PR and main checks built both packages, a manual staging dispatch built them again and a manual publish dispatch rebuilt them a further time. Deterministic archives reduced risk but a package rebuilt after approval was not the original tested object. Local packaging is useful for development, but release automation must be the single publisher.

Build and smoke both independent archives through the ordinary main Actions package job and stage an unreleased VERSION in the immutable, run-/attempt-/SHA-specific Actions artifact. Keep the published version unchanged for process-only changes. Require exact main push evidence from all three checks plus the released Stack Kind lane before a joint release. The G2 review records source SHA, package run and immutable artifact IDs, archive hashes and manifest hash, qualification and scope. After G2 the separate publish branch of the same workflow downloads that candidate; it must not invoke build or smoke. Validate exact run provenance, artifact identity, approved manifest and assets. Use scoped workflow token. Create only a matching release draft, compare bytes before promoting Latest; on retry resume only a matching draft and upload only missing accepted files. Reject unknown/mismatched assets, expired candidates, stale revisions and existing tags. No clobber or other distribution route.

Reuse the exact-SHA successful Stack main push evidence for released Kind rather than repeat offline/race tests there. Shared offline checks and package build have a single CI owner; module-specific checks and official/source Gate CLI parity remain, as do all live Kind scenarios, sandbox safety, licensing, integrity, security scans and arm64 compile-only checks. EKS remains separate, explicitly scoped and optional for Stack; cleanup is not gated on unrelated unit tests. No Stack qualification may establish Gate compatibility or vice versa.

## Consequences

A future normal release uses one official main candidate build (PR CI remains a different revision/check), one released live Kind run, one human G2 and one promotion, with exact payload continuity. Artifacts expire; an expired or missing candidate requires one new staging run and new G2, not an automatic rebuild during publish. Open-source workflow artifacts are temporary and contain no secrets or customer inputs. An actual official release is visible only after promotion. Evidence for a different source, upstream or payload cannot be silently reused.

See [CI/CD runbook](../ci-cd.md), [release guard](../../scripts/release_guard.py) and [workflow](../../.github/workflows/release.yml). This is a process decision, not a claim of new product qualification or an instruction to publish.
