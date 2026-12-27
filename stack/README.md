# Stack server

This Go module builds independently from the controller. It uses the official MCP Go SDK and Kubernetes client-go. Its only runtime transport is stdio.

[Stack 0.2.0](RELEASE.md) targets Controller v0.8.5. Try [offline adoption and connected profiles · EN / PT-BR](../docs/adoption-085.md) and read [the qualification matrix](../docs/qualification-085.md). The `compatibleController` field identifies the configured baseline, defaulting to v0.5.0. Verify deployment pins and reader coverage independently. The earlier conformance bundle remains a separate fixture.

| Path | Responsibility |
| --- | --- |
| cmd/iacstack-mcp | Select offline mode or an explicit profile and kubeconfig |
| cmd/iacstack-confirm | Review and sign a short-lived ticket on a protected terminal |
| examples/client | Connect a local Go SDK client and send JSON calls |
| internal/stack | Project public Kubernetes contracts and submit authorized requests |
| e2e | Qualify the compiled server against a disposable Kind installation |

[Setup in English and Portuguese](../docs/local.md) · [Security and RBAC](../docs/security.md) · [Test evidence](../docs/qualification.md) · [Apache-2.0](../LICENSE)
