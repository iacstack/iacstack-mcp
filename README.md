# IaC Stack MCP

Local [Model Context Protocol](https://modelcontextprotocol.io/) integration for [IaC Stack](https://iacstack.io). The [Stack module](stack) is a standalone Go V1 candidate for Controller v0.5.0. It combines diagnostics and explicitly enabled, signed requests in one installation. No package, tag, registry or marketplace release has been published here.

[Install and connect · EN / PT-BR](docs/local.md) · [Access and safety](docs/security.md) · [Kind qualification](docs/qualification.md) · [Development retry · EN / PT-BR](docs/retry-development.md) · [Contract backlog](ROADMAP.md)

### What you can do

- Inspect fleet health, unresolved drift, managed approval, failures, visible prerequisites, retained requests and current attempts. Follow an exact Workflow UID to steps, a sanitized log tail, authorized artifact names and any recorded policy decision.
- With opt-in authorization, ask for reconciliation through an existing slot or create an immutable OnDemand request with approved runtime values. Review and sign each operation separately. Track the result by request UID.
- Keep existing GitOps, workflows, policy, approval and technical authorization in control. There is no Stack mutation, generic shell, state reader, direct apply, approval action or administrative retry. Manual retry and drift windows report Unsupported on v0.5.0.
- On a separately verified [development controller](docs/retry-development.md), a restricted profile can request one new attempt for an eligible failure. The reviewed request pins the failed Workflow UID and frozen snapshot. This capability is disabled by default.

### Build from source

```sh
cd stack
go test ./...
go build -trimpath -o bin/ ./cmd/...
go build -trimpath -o bin/stack-console ./examples/client
```

See [local setup](docs/local.md) for the explicit static kubeconfig, profile and stdio settings. Read-only is the default. Keep all writes disabled unless the independent confirmation and authorization boundaries are in place.

**Em português** — Consulte a frota e as dependências visíveis, confira o histórico disponível e acompanhe pedidos. Operações exigem autorização efetiva e confirmação externa vinculada ao pedido. Veja o [guia local em português](docs/local.md#uso-local-em-português).

The shared repository is organized by independent component. IaC Policy Gate MCP is deferred. No evaluator is included. [RFC-006](https://github.com/iacstack/iac-stack-controller/blob/main/docs/design/rfc-006-mcp-integration.md) provides design context.

[Apache License 2.0](LICENSE)
