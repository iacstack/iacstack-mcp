# 0010 · Promote Stack 0.2.0 independently

Scope approved for Stack 0.2.0 only. [ADR 0009](0009-local-component-versions.md) separated the versions. The last joint tag remains v0.1.0. Republishing Gate under a new tag would misidentify it.

Keep the single-candidate rules of [ADR 0007](0007-single-candidate-promotion.md). Run all three PR and main checks. Build only the Stack distribution with `--release-stack`. Use `stack/VERSION` and `stack/RELEASE.md`, check Gate stays at 0.1.0 and reject any extra archive, even with a matching checksum. The package includes the runner build recipe and a helper for the pinned public CLI. Operators supply compatible images. Keep development packages ineligible.

The main `released` lane qualifies Controller 0.8.5. The separate [recipe lab](../runner-020.md) requires individual human review. Record its outcome and compare installed binary hashes across revisions. Inspect and obtain G2 for the exact main Actions candidate as described in [CI/CD](../ci-cd.md). Promote those bytes with the existing workflow token. No changes to repository permissions or branch protections.

Only `iacstack-mcp_v0.2.0_linux_amd64.tar.gz` and `SHA256SUMS` belong to this tag. Gate users should follow the [explicit v0.1.0 link](https://github.com/iacstack/iacstack-mcp/releases/tag/v0.1.0) because Latest is repository-wide. A future version or different asset set requires a new scope decision.
