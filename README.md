# IaC Stack MCP and IaC Policy Gate MCP

Local [Model Context Protocol](https://modelcontextprotocol.io/) integration for [IaC Stack](https://iacstack.io). Choose either independent local stdio server. Each has its own Go module, executable, console, profile and permissions. Both use the official Go SDK v1.9.1 and protocol 2025-11-25.

| Component | Inputs and dependencies | Guide |
| --- | --- | --- |
| [iacstack-mcp](stack) | Explicit static kubeconfig, one authorized namespace, Controller v0.5.0 or separately pinned development build | [EN / PT-BR](docs/local.md) |
| [iac-policy-gate-mcp](policy-gate) | Local allowlisted plan or IAM JSON, verified Policy Gate v1.2.1 CLI and trusted policies. No Kubernetes dependency | [EN / PT-BR](policy-gate/README.md) |

[Packages and installation · EN / PT-BR](RELEASE.md) · [Qualification](QUALIFICATION.md) · [Architecture decisions](docs/adr/README.md) · [Build and release](scripts/README.md) · [Architecture](docs/architecture.md) · [CI/CD](docs/ci-cd.md)

## IaC Stack MCP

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

## IaC Policy Gate MCP

Review local Terraform and OpenTofu JSON plans and standalone IAM documents. Inspect enabled packs, the real CLI decision, findings and unresolved observations. Export sanitized SARIF locally when explicitly configured. There is no approval, apply, effective IAM calculation or remote upload. The Stack server can still read the recorded decision on an authorized execution independently.

**Em português** — Para avaliar um plano ou documento IAM já cadastrado, siga o [guia do Policy Gate](policy-gate/README.md#guia-em-português). Mantenha o CLI, o perfil e os arquivos de revisão em uma conta separada das credenciais do cluster. Veja os [limites de segurança](policy-gate/security.md) e as [evidências da avaliação](policy-gate/qualification.md).

[RFC-006](https://github.com/iacstack/iac-stack-controller/blob/main/docs/design/rfc-006-mcp-integration.md) provides design context.

[Apache License 2.0](LICENSE) · [Gate attribution](policy-gate/NOTICE) · [Third-party license collection](scripts/notices.py)
