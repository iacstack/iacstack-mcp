# IaC Stack MCP

Optional [Model Context Protocol](https://modelcontextprotocol.io/) integrations for the IaC Stack ecosystem.

**Status: planned / pre-implementation.** This repository has been initialized for development. No server, package, or release is available yet.

## Planned components

| Component | Purpose |
| --- | --- |
| IaC Stack MCP | Kubernetes-based infrastructure diagnosis, fleet and dependency visibility, execution evidence, and explicitly authorized reconciliation and OnDemand requests. |
| IaC Policy Gate MCP | Local, read-only evaluation of Terraform/OpenTofu plan JSON against versioned policies, with structured findings and explanations. |

The components will be independently installable and versioned. Neither is required by the controller or Policy Gate. The Stack MCP uses existing Kubernetes APIs and authorization contracts; it does not modify declarative GitOps intent, approve changes, or execute infrastructure directly. The Gate MCP does not require a cluster.

## Design and documentation

- [RFC-006 — MCP integration](https://github.com/iacstack/iac-stack-controller/blob/main/docs/design/rfc-006-mcp-integration.md)
- [IaC Stack Controller](https://github.com/iacstack/iac-stack-controller) · [Documentation](https://iacstack.io)
- [IaC Policy Gate](https://github.com/iacstack/iac-policy-gate) · [Documentation](https://policygate.iacstack.io)

Installation and compatibility instructions will be provided after implementation and qualification.

## License

[Apache License 2.0](LICENSE).
