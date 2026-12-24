# Stack MCP

Standalone Go module under Apache-2.0. This first internal milestone implements the diagnostic contract for IaC Stack Controller v0.5.0. The V1 review also requires the operations milestone and Kind qualification.

Build with Go 1.27.5 from this directory.

```sh
go test ./...
go build -trimpath -o iacstack-mcp ./cmd/iacstack-mcp
./iacstack-mcp -config /absolute/profile.json -kubeconfig /absolute/kubeconfig
```

Start through an MCP client over stdio. Example read profile for a single namespace and trusted static kubeconfig with embedded CA and client certificate/key or bearer token.

```json
{"cluster":"lab","context":"kind-lab","namespace":"team","workflowNamespace":"team","artifacts":["policy-report"],"logs":false}
```

Grant namespaced get/list on iacstacks and iacstackrunrequests, get on named iacstackreconcilerequests as needed. Optional evidence needs get on workflows, then list/get on pods and get on pods/log for log tails. Missing fields remain unknown. A continuation token belongs to the same filters and session. No cloud, shell, repository, state or artifact-content access.

EN — Which stacks have unresolved drift? Inspect the current attempt and prerequisite graph of ansible.

PT-BR — Quais stacks têm drift pendente? Confira a tentativa atual e as dependências de ansible.
