# ADR 0009 · Local component versions

Accepted for local development, 2026-12-26. Extends [0008](0008-stack-typed-requests-and-evidence.md). [0006](0006-release-evidence.md) and [0007](0007-single-candidate-promotion.md) continue to govern distribution.

## Context and decision

One repository version protected joint release identity. Bumping it for Stack alone would also relabel Gate. Keeping it as the Stack server version would hide the new contract from local consumers.

Use the existing generator with stack/VERSION for Stack and root VERSION for Gate and the repository. Build one explicitly selected development archive from a clean commit. Include the component, commit, tree, version, license, notices and hashes. Keep the development marker separate from release notes. A mixed pair cannot carry a single joint version.

## Consequences and validation

Check generated constants, install the local archive and compare its identity with the stdio server. Keep qualification independent and preserve the upstream Gate CLI pin. A local archive cannot be promoted. Joint packaging stays blocked while versions differ. Any change to tags, public selection or promotion requires a separate decision and reviewed official workflow.
