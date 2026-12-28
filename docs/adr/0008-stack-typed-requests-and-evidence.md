# ADR 0008 · Stack typed requests and evidence

Accepted · 2026-12-25 · Design decision. Runtime validation pending.

## Context and alternatives

String consent cannot distinguish false from text. A bulk operation would conflate independent authority.

## Decision, consequences and validation

Retain read-only defaults and legacy consent. Require consent/v2 for typed operations, one independently reviewed target and a dedicated check permission. Aggregate only reads. Bind evidence to live identities, recheck expiry and permissions, retain unknown delivery and test lost responses. Keep shared release versioning independent of Stack development.

[Design](../design/stack-tools-v2.md) · Related decisions [0001](0001-independent-local-servers.md), [0002](0002-stack-diagnostics.md), [0003](0003-delegated-requests.md), [0004](0004-retry-capability.md), [0006](0006-release-evidence.md), [0007](0007-single-candidate-promotion.md)
