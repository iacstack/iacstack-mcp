# IaC Stack MCP v0.2.0

Standalone Stack server, terminal console and independent confirmation utility for Linux amd64. Controller v0.8.5 is the selected contract. The existing [Policy Gate MCP v0.1.0](https://github.com/iacstack/iacstack-mcp/releases/tag/v0.1.0) keeps its own unchanged package.

- Explore pinned bilingual guides, draft and compare public intents, check one enrolled workflow and prepare local feedback without cluster credentials.
- Generate Terraform or OpenTofu recipes with the official plugin and an explicitly enrolled compatible runner digest. The base images alone lack required tools. The host provides the runner, storage, identity and review path. No automatic Ansible or shell generation.
- Inspect Argo and Tekton evidence, selected current public data and retained requests. Run, reconcile, check and retry require scoped grants and separate signed confirmation. The MCP never approves plans.

Download the archive and SHA256SUMS from this release. In a new directory run

```sh
sha256sum --strict -c SHA256SUMS
tar -xzf iacstack-mcp_v0.2.0_linux_amd64.tar.gz
cd iacstack-mcp_v0.2.0_linux_amd64
sha256sum --strict -c BINARIES.sha256
bin/stack-console -server "$PWD/bin/iacstack-mcp" -offline
```

```json
{"name":"get_guides","arguments":{"topic":"start","language":"pt-BR"}}
```

[English and Portuguese guide](https://github.com/iacstack/iacstack-mcp/blob/v0.2.0/docs/adoption-085.md) · [Runner prerequisites](https://github.com/iacstack/iacstack-mcp/blob/v0.2.0/docs/runner-020.md) · [Qualification](https://github.com/iacstack/iacstack-mcp/blob/v0.2.0/docs/qualification-085.md)

**Português** — Baixe o pacote e a lista de checksums desta versão. Execute os comandos acima em uma pasta nova. Comece sem cluster. Para gerar receitas, confira o guia de pré-requisitos e configure o plugin e uma imagem compatível por digest. Ansible e scripts têm guias. O MCP não aprova planos. O pacote do Policy Gate permanece na v0.1.0.
