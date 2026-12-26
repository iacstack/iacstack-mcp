# Stack server

This Go module builds independently from the controller. It uses the official MCP Go SDK and Kubernetes client-go. Its only runtime transport is stdio.

The 0.2.0 development build targets the Controller v0.8.0 contract. Its `capabilities` response reports the server version. The existing `compatibleController` field identifies the historical v0.5.0 API baseline. It cannot establish the connected version or qualify a new runtime. Verify exact deployment pins and reader coverage independently.

| Path | Responsibility |
| --- | --- |
| cmd/iacstack-mcp | Start one server with an explicit profile and kubeconfig |
| cmd/iacstack-confirm | Review and sign a short-lived ticket on a protected terminal |
| examples/client | Connect a local Go SDK client and send JSON calls |
| internal/stack | Project public Kubernetes contracts and submit authorized requests |
| e2e | Qualify the compiled server against a disposable Kind installation |

[Setup in English and Portuguese](../docs/local.md) · [Security and RBAC](../docs/security.md) · [Test evidence](../docs/qualification.md) · [Apache-2.0](../LICENSE)
