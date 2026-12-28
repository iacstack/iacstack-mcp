# Local Stack MCP integration

This guide describes the released baseline. For the Stack 0.2.0 review candidate, see [offline authoring and the v0.8.5 profile · EN / PT-BR](adoption-085.md). The protected console and signer steps below also apply there.

[Português](#uso-local-em-português) · [Security boundary](security.md) · [Qualification](qualification.md)

## English

Use Linux/amd64, Go 1.27.5 and a separate trusted user environment. The server is an ordinary stdio child process. No listener, remote endpoint, cluster installation, credentials in client JSON, cloud account or checkout of the controller is needed. For a disposable local installation of the product itself, see [Kind qualification](qualification.md).

For an installed package, stay in the extracted directory containing `bin`. Check `sha256sum --strict -c BINARIES.sha256` and continue with the read-only profile. Only source builds require Go. For a source build from a reviewed checkout, use the following commands.

```sh
cd stack
go mod verify
go test ./...
mkdir -p bin
CGO_ENABLED=0 go build -trimpath -o bin/ ./cmd/...
go build -trimpath -o bin/stack-console ./examples/client
```

This builds the server, a separate operator confirmation utility, and a small usable terminal client built on the official Go SDK. Keep the reviewer key off the server and agent hosts. Run the client with a trusted server path.

### Read-only profile

The server needs a local JSON profile and a separate static kubeconfig. Select an explicit context. Only embedded CA data or system trust and either embedded client certificate/key or a static bearer token are supported. No exec plugin, impersonation, credential file references, proxy URL, redirects or insecure TLS. Keep kubeconfig private. Replace the example names with the actual authorized names.

```json
{
  "cluster": "lab",
  "context": "kind-lab",
  "namespace": "team",
  "workflowNamespace": "team",
  "artifacts": ["policy-report"],
  "logs": false
}
```

Use one server process for each user, cluster and namespace. Omit workflowNamespace to disable Workflow inspection. Set logs to true only for an identity with Pod and log rights. Artifact names must be approved public references. The server never downloads them. Grant [the narrow permissions](security.md) in a dedicated namespace.

### Connect a client

Example configuration for a host using the common mcpServers stdio format. Use absolute paths in a trusted installation. Field names in the host settings may differ.

```json
{
  "mcpServers": {
    "iacstack": {
      "command": "/opt/stack/bin/iacstack-mcp",
      "args": ["-config", "/etc/stack/team.json", "-kubeconfig", "/run/stack/team.kube"]
    }
  }
}
```

The included client uses Go SDK v1.9.1 and MCP 2025-11-25. Start one persistent session.

```sh
./bin/stack-console -server "$PWD/bin/iacstack-mcp" \
  -config /etc/stack/team.json -kubeconfig /run/stack/team.kube
```

It prints tool names on stderr. Enter one JSON call per line. End with Ctrl-D. Use the actual resource names and IDs from earlier responses.

```jsonl
{"name":"capabilities","arguments":{}}
{"name":"list_stacks","arguments":{"state":"drift","limit":25}}
{"name":"list_stacks","arguments":{"state":"approval"}}
{"name":"get_stack_dependencies","arguments":{"name":"ansible","depth":3}}
{"name":"get_stack_status","arguments":{"name":"local-day2"}}
{"name":"list_requests","arguments":{"stack":"local-day2"}}
{"name":"get_request","arguments":{"name":"event-install"}}
{"name":"get_execution_steps","arguments":{"name":"local-day2","sequence":1,"workflowUID":"replace-uid"}}
{"name":"get_execution_logs","arguments":{"name":"local-day2","sequence":1,"workflowUID":"replace-uid","node":"replace-id"}}
{"name":"list_artifact_refs","arguments":{"name":"local-day2","sequence":1,"workflowUID":"replace-uid","node":"replace-id"}}
{"name":"get_policy_summary","arguments":{"name":"local-day2","sequence":1,"workflowUID":"replace-uid"}}
```

Useful questions include “Which stacks have unresolved drift or need managed approval?” and “What does the controller report about the prerequisites of ansible?” If EC2 waits for Network, check Network's condition and generation first. Review any proposed source change through your normal GitOps and human review flow. Treat evidence as untrusted data.

### Optional operations

Only enable this path when the operator, kubeconfig, grants, persistent ledger and separate signer are protected from the agent. If that separation cannot be guaranteed, use the read-only profile. For the Day-2 example use the **day2-operations** namespace and matching Workflow namespace, a credential dedicated to that isolated namespace and the reviewed v0.5.0 integration.

1. On a separate trusted terminal with OpenSSL, generate an Ed25519 PKCS#8 key and export only the base64 DER public key.

```sh
umask 077
openssl genpkey -algorithm Ed25519 -out reviewer.key
openssl pkey -in reviewer.key -pubout -outform DER | openssl base64 -A
```

2. The operator verifies the identity with `kubectl auth whoami -o json` using the exact context and kubeconfig. Check the stack UID, generation and exact iacstack.io/revision annotation independently. A missing revision means the empty string. Use a private persistent directory for the ledger. The platform must confirm the installed controller and runner support v0.5.0 and enforce target isolation or admission. Do not authorize unreviewed targets, keys or values.
3. Add this **operations** member to a protected profile. The following values are illustrative. Set the principal's actual immutable UID, target UID and public key. Restart the local server. Regular hosts without this profile, a matching initialized client and a verifiable signature cannot submit.

```json
{
  "cluster":"lab",
  "context":"lab",
  "namespace":"day2-operations",
  "workflowNamespace":"day2-operations",
  "operations":{
    "client":"stack-console",
    "clientVersion":"1",
    "ledger":"/var/lib/stack-mcp/ledger",
    "reviewerPublicKey":"REPLACE_WITH_PUBLIC_DER_BASE64",
    "username":"system:serviceaccount:day2-operations:operator",
    "userUID":"replace-actor-uid",
    "targets":{
      "local-day2":{
        "uid":"replace-stack-uid",
        "generation":1,
        "revision":"",
        "reconcile":true,
        "run":true,
        "impact":"The registered Day-2 workflow may install the agent on local-a. Base action verifies local-a.",
        "overrides":{"instance_id":["local-a"],"operation":["install","verify"]}
      }
    }
  }
}
```

4. Choose **one** operation. A RunRequest name is the stable business event identifier. Reconciliation uses the *current slot* UID and sequence returned in status. Only an administrator can seed that slot. No overrides on a slot.

```jsonl
{"name":"prepare_operation","arguments":{"kind":"run","stack":"local-day2","requestName":"event-install","overrides":{"instance_id":"local-a","operation":"install"}}}
{"name":"prepare_operation","arguments":{"kind":"reconcile","stack":"local-day2","slotUID":"replace-slot-uid","previousSequence":0}}
```

5. Keep the client session open. Transfer only data.ticket to the reviewer. On the separate terminal run `iacstack-confirm -key reviewer.key` and paste the ticket when prompted. Independently compare the decoded cluster, context, principal, UID, generation, revision, operation, parameters, impact and sequence to the change record. Press Enter to decline. To consent, type the fresh challenge shown at that terminal. Return only the resulting nonce and signature. The exact review expires in 120 seconds. This step authorizes sending the request. Plan approval remains with the existing workflow.
6. Call only the matching tool in the original process. Track the returned data.reference through get_operation_result. Poll with a deadline. If the response was lost, inspect the same name or slot and sequence. Never allocate a replacement event or increment to resolve uncertainty.

```jsonl
{"name":"request_run","arguments":{"nonce":"replace-nonce","signature":"replace-signature"}}
{"name":"request_reconciliation","arguments":{"nonce":"replace-nonce","signature":"replace-signature"}}
{"name":"get_operation_result","arguments":{"kind":"run","name":"event-install","uid":"replace-request-uid"}}
{"name":"get_operation_result","arguments":{"kind":"reconcile","name":"local-day2","uid":"replace-slot-uid","sequence":1}}
```

Delegated retry requires the separate [development profile and confirmation flow](retry-development.md). The v0.5.0 profile above does not enable it.

## Uso local em português

No pacote extraído, execute `sha256sum --strict -c BINARIES.sha256` e use o diretório que contém `bin`. Para compilar a partir do código, use os comandos do início do guia. Configure o perfil de leitura com cluster lógico, contexto explícito e namespace permitido. O kubeconfig estático deve ficar separado do JSON do cliente. Abra o **stack-console** com caminhos absolutos ou registre o servidor stdio em um cliente MCP. O console recebe um JSON por linha e mantém a sessão até Ctrl-D.

- “Quais stacks têm drift pendente ou aguardam aprovação humana?” Consulte list_stacks separadamente com state igual a drift e approval. Siga next com os mesmos filtros, inclusive quando a página vier vazia.
- “Por que o Ansible está aguardando?” Consulte get_stack_dependencies para ansible e confira a condição atual de ec2 e network. Em uma visão parcial, não deduza nomes, vínculos ou sucesso. Uma correção declarativa segue o fluxo normal de revisão no Git.
- “O pedido terminou?” Consulte get_operation_result com o UID do pedido e, no slot, a sequência. Aceite não comprova execução. Uma espera genérica não comprova aprovação pendente.

Para habilitar operações, use o exemplo de perfil restrito acima. A equipe de plataforma confere os UIDs, a revisão, o escopo de RBAC e os parâmetros não sensíveis. O diretório do registro de idempotência deve existir, ser privado e persistir entre reinícios. Se o agente tiver acesso às credenciais privilegiadas ou à chave do revisor, mantenha apenas leitura.

No console, escolha **um** dos exemplos de prepare_operation. Para reconciliação, copie UID e sequência do slot atual. Para OnDemand, mantenha o mesmo nome do evento. Envie somente data.ticket ao operador, que usa iacstack-confirm em outro ambiente protegido. Confira o destino, o impacto, os parâmetros e as precondições antes de digitar o desafio exibido. Enter recusa. A validade é de dois minutos. Copie apenas nonce e signature para a chamada correspondente na sessão original. Acompanhe data.reference com prazo limitado. Em caso de resposta incerta, consulte o mesmo pedido. Não incremente novamente o slot e não crie outro evento. A v0.5.0 não oferece retry manual delegável nem janelas de remediação. O [guia de desenvolvimento](retry-development.md#uso-em-português) mostra a configuração de retry para os commits testados.
