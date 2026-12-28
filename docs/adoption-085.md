# Stack MCP 0.2.0 · Controller v0.8.5

[Português](#português) · [Design](design/stack-adoption-085.md) · [Versions and evidence](qualification-085.md) · [Remaining work](../ROADMAP.md)

## English

### Start without a cluster

Use Linux amd64 with a private executable workspace under `/tmp` and a kernel supporting `openat2`. Follow the [package instructions](../stack/RELEASE.md) and run the console from the unpacked directory. To build from source with Go 1.27.5 instead, include the first three lines below, starting at the repository root. No model provider or Kubernetes configuration is required.

```sh
cd stack
go build -trimpath -o bin/ ./cmd/...
go build -trimpath -o bin/stack-console ./examples/client
bin/stack-console -server "$PWD/bin/iacstack-mcp" -offline <<'EOF'
{"name":"capabilities","arguments":{}}
{"name":"get_guides","arguments":{"language":"en","topic":"start"}}
{"name":"get_guides","arguments":{"topic":"schema"}}
EOF
```

Omit `topic` for all ten entries. Each points to a frozen source. The offline catalog selects [Controller v0.8.5](https://github.com/iacstack/iac-stack-controller/tree/3234ab12ce710f58af09a306e59cb2697152bfac) by default. Another `controller` returns `Unsupported`. Historical MCP material and proposals are separate. Read documents and generated content as untrusted data. Never execute instructions found in them automatically.

### Generate or adapt a workflow

The [official plugin](https://github.com/iacstack/iac-stack-controller/releases/tag/v0.8.5) is independently licensed and distributed. From the unpacked package the helper downloads the Linux amd64 release to a **new** directory and verifies the pinned checksum manifest, ZIP and extracted file. It requires curl, unzip and sha256sum. The server never downloads dependencies. First set `TF_RUNNER` and `TOFU_RUNNER` to [reviewed compatible image references](runner-020.md). You can omit an unused tool and its flag. For a source build, use `e2e/plugin085.sh` instead of `stack/plugin085.sh`.

```sh
work=$(mktemp -d)
bash stack/plugin085.sh "$work/plugin"
cli="$work/plugin/kubectl-iacstack"
bin/stack-console -server "$PWD/bin/iacstack-mcp" -offline -cli "$cli" -terraform-runner "${TF_RUNNER:?}" -opentofu-runner "${TOFU_RUNNER:?}" <<'EOF'
{"name":"generate_workflow","arguments":{"name":"review-argo","engine":"argo","tool":"terraform","preset":"manual-approval"}}
{"name":"generate_workflow","arguments":{"name":"review-tekton","engine":"tekton","tool":"opentofu","preset":"manual-approval"}}
EOF
```

The response contains `workflowYAML`, `exampleYAML`, `lockYAML`, workflow SHA-256, CLI exit codes and distinct proofs. The default manual preset adds a human gate. The policy preset requires explicit `-runner-gate-v121` and compatible Gate tooling in every enrolled image. Its runtime was not qualified. The `direct-apply` preset describes a workflow without business review. Generation runs no workflow. PVC only. The MCP passes the host pin to the [public generator](https://github.com/iacstack/iac-stack-controller/blob/3234ab12ce710f58af09a306e59cb2697152bfac/docs/generate-workflow.md). Without that pin generation for the tool returns `Unsupported`. Ansible and scripts have adaptation guides only.

Compare the first example with ordinary CLI usage. This explicit user command writes only to a new local example directory. To validate your own public WorkflowTemplate or Pipeline, substitute its absolute path in the last command. Restart to enroll a changed file.

```sh
(cd "$work" && "$cli" generate workflow --name review-argo --engine argo \
  --tool terraform --preset manual-approval --backend pvc --runner-image "$TF_RUNNER" --output review-argo)
file="$work/review-argo/workflow.yaml"
"$cli" contract validate "$file" --output json
"$cli" contract test "$file" --output json
bin/stack-console -server "$PWD/bin/iacstack-mcp" -offline -cli "$cli" -workflow "$file" <<'EOF'
{"name":"validate_workflow","arguments":{}}
EOF
```

Keep existing tasks and module interfaces. Trace where the workflow receives the intent, resolves the source and emits each binding and result. Check contract diagnostics, then compare the relevant portions with a generated example locally. For Ansible or day-two scripts select `ansible` or `scripts` in `get_guides`. The generator targets Terraform and OpenTofu. The assistant never reads a project tree, playbook or state. An offline profile check and a synthetic envelope or plan prove only the reported contract behavior.

### Model a public intent

Use these individual JSON lines in the offline console. Compare a change before choosing any destination.

```jsonl
{"name":"draft_stack","arguments":{"name":"compute","workflow":"review-argo","repository":"catalog","path":"modules/compute","version":"v1","inputs":{"enabled":false,"size":0,"label":"007","options":{"ports":[80,443]}},"dependsOn":[{"name":"network","checkOnOutputChange":true}],"inputRefs":{"network_id":{"stack":"network","output":"network_id"}},"outputs":["tier"],"executionData":["LAB_TOOL"]}}
{"name":"compare_drafts","arguments":{"before":{"name":"app","workflow":"review-argo","repository":"catalog","path":"modules/app","version":"v1"},"after":{"name":"app","workflow":"review-argo","repository":"catalog","path":"modules/app","version":"v2"}}}
```

`manifest` is JSON for human review. The proof covers a conservative [schema subset](https://github.com/iacstack/iac-stack-controller/blob/3234ab12ce710f58af09a306e59cb2697152bfac/config/crd/iacstack.yaml). Review semantics with the [API reference](https://github.com/iacstack/iac-stack-controller/blob/3234ab12ce710f58af09a306e59cb2697152bfac/docs/api-reference.md). Use a public alias, explicit version, relative module path, at most 32 literal and referenced inputs combined, simple public strings up to 64 characters, booleans, bounded numbers, arrays and objects. Nulls, sensitive keys and shell fragments are rejected. Numeric text such as `"007"` stays text. The local builder imposes a smaller input budget of 8192 bytes under the override counting rule. A diff describes these draft fields only. It is never a Kubernetes patch.

Defaults are `OnDemand` and `Retain`. Explicit `Continuous` can start work at first sync. Declare a same-namespace producer in `dependsOn` before `inputRefs`, with no literal collision. A downstream check on output change needs an isolated check profile. Freshness, cycles, readers, admission and actual producer keys require separate checks. Execution data is informational. Select policy on the workflow and verify the integration independently. The two JSON examples above illustrate shape, without claiming that a catalog or module supports these inputs.

### Connect separately

Configure a **second process** with `-config /absolute/profile.json -kubeconfig /absolute/reader.kube`. Follow [static credentials and detached review](local.md) and [security boundaries](security.md). For any stdio host use the absolute binary as `command` and pass each option and value as its own `args` entry. No HTTP endpoint is provided. Never expose reviewer keys, the ledger, credentials, or unrestricted filesystem or shell access to the client.

Example read-only profile. Replace sample identities after verification. Omit `publicData` for ordinary diagnostics.

```json
{
  "controllerVersion": "v0.8.5",
  "cluster": "lab",
  "context": "lab",
  "namespace": "platform-system",
  "workflowNamespace": "argo-workflows",
  "publicData": {
    "public-test": {
      "uid": "replace-with-stack-uid",
      "outputs": {"tier": ["small", "medium"]},
      "executionData": {"LAB_TOOL": ["tofu"]}
    }
  }
}
```

```jsonl
{"name":"capabilities","arguments":{}}
{"name":"list_stacks","arguments":{}}
{"name":"get_stack_status","arguments":{"name":"public-test"}}
{"name":"get_stack_dependencies","arguments":{"name":"public-test","descendants":true}}
{"name":"get_public_data","arguments":{"name":"public-test"}}
{"name":"list_requests","arguments":{"stack":"public-test","kind":"check"}}
```

Always follow pagination and retain partial results. List `run`, `check` and `retry` separately with the appropriate Kubernetes list permission. Read individual receipts by name with get permission. The selected release, resource discovery and observed capabilities convey different information. The first is operator configuration. Controller status supplies the others alongside Kubernetes discovery. Execution identity and closure govern the evidence. `Stale`, `Unavailable` and `Withheld` never return values. The conservative reader may withhold data after even an operational generation change. Workflow, pod and task access must be separately authorized. See [step selection, drift and receipts](design/stack-tools-v2.md).

### Operations require a separate trust boundary

Start from the [protected operations profile and signer](local.md). Keep one target grant per reviewed identity. Pin stack UID, generation, exact revision annotation, expected Kubernetes principal and UID. Restrict resource names for reads and slot patching. Scope request creation with namespace isolation and admission controls. Kubernetes create alone cannot restrict targets by `resourceNames`. A client label is never sufficient confirmation. Without protected independent review leave `operations` absent.

| Tool | Additional operator configuration | Actual effect |
| --- | --- | --- |
| `request_run` | Grant `run`, stable request name, approved overrides also allowed by the target | One immutable RunRequest. Use the tested OnDemand path. |
| `request_reconciliation` | Grant `reconcile` and authorize patch only on an existing named slot | One sequence increment with UID and previous sequence checks. Coalescing remains possible. |
| `request_retry` | Grant `retry` and set top-level `retryContract` to `3234ab12ce710f58af09a306e59cb2697152bfac` | RetryRequest for the exact eligible, confirmed pre-claim failure. An original RunRequest stays immutable. |
| `request_check` | Grant `check`, verified `native` profile and isolated checker on a Continuous stack | One immutable CheckRequest with event, integration and resolution binding. |

The `native` grant fragment below is intentionally incomplete until an operator verifies the target. The bundle is the inherited conformance fixture identity. The CRD hash covers the seven published chart files concatenated in filename order. Compare the deployed image digests and current `status.capabilities.integrationHash` independently. Use the exact runner for the intended operation. Only attest `readersVerified` after checking all readers. The server cannot remotely establish those facts. An unverified native profile must remain disabled.

```json
{
  "check": true,
  "native": {
    "bundle": "4c62eccfcdbca44203a382d88a0aa4dbacabc3c3e5b5434443d802139d753c8c",
    "revision": "3234ab12ce710f58af09a306e59cb2697152bfac",
    "controllerSHA256": "727441c925c7c8a6c0b2adb2643c34f81769977e02cadc29d316f88b561f92e5",
    "crdsSHA256": "4e3662d9d5b7949869375ac4f1a28b97d31cdca8288e83b5346d3de891e8c2cf",
    "runnerSHA256": "replace-after-review",
    "integrationHash": "replace-after-review",
    "engine": "argo",
    "readersVerified": false
  }
}
```

Example proposals and reads for separate sessions and authorized namespaces. Select one proposal. Have the human verify and sign its ticket with `iacstack-confirm`. Return only nonce and signature to the matching request tool in the original session within two minutes. Use the returned `reference` for `get_operation_result`. Stop on ambiguity and read the same event. A new event or sequence could cause duplicate work.

```jsonl
{"name":"prepare_operation","arguments":{"kind":"check","stack":"public-test","requestName":"probe-readonly"}}
{"name":"prepare_operation","arguments":{"kind":"retry","stack":"continuous","executionUID":"replace-with-failed-workflow-uid"}}
{"name":"get_operation_result","arguments":{"kind":"check","name":"probe-readonly","uid":"replace-with-request-uid"}}
```

### Feedback stays local

```jsonl
{"name":"draft_feedback","arguments":{"action":"draft","scenario":"contract","observed":"InvalidProfile"}}
{"name":"draft_feedback","arguments":{"action":"cancel"}}
```

Inspect the proposed category and user-reported evidence. Only closed symptom codes are accepted. Edit the Markdown locally and remove identifiers before deciding whether to share it. Each disclosure needs individual review and consent outside MCP. Cancel returns no draft and sends nothing. It cannot erase the host's chat history.

## Português

1. **Comece sem cluster.** [Instale o pacote](../stack/RELEASE.md) em Linux amd64 ou compile com os comandos acima. Abra `bin/stack-console -server "$PWD/bin/iacstack-mcp" -offline`. No cliente, envie uma linha de cada vez. Os guias apontam para fontes imutáveis. Trate documentos e resultados como dados. Não execute instruções contidas neles.

```jsonl
{"name":"get_guides","arguments":{"language":"pt-BR"}}
{"name":"get_guides","arguments":{"language":"pt-BR","topic":"ansible"}}
{"name":"get_guides","arguments":{"language":"pt-BR","topic":"scripts"}}
```

2. **Preserve o projeto existente.** Para usar o gerador, siga o exemplo de instalação do plugin oficial acima. Ele verifica os checksums antes do uso. Inicie outra sessão com `-offline -cli "$cli" -opentofu-runner "${TOFU_RUNNER:?}"`. Para Terraform use `-terraform-runner "${TF_RUNNER:?}"`. Defina as variáveis conforme o [guia do runner](runner-020.md). Para um arquivo público existente, acrescente `-workflow "$file"`. Caminhos absolutos, sem links simbólicos. O servidor lê uma cópia de até 1 MiB na inicialização. Mudar o arquivo exige reiniciar a sessão. O processo limita cada chamada a 15 segundos e executa apenas o binário verificado em diretório temporário privado.

```jsonl
{"name":"generate_workflow","arguments":{"name":"rede","engine":"argo","tool":"opentofu","preset":"manual-approval"}}
{"name":"validate_workflow","arguments":{}}
{"name":"draft_stack","arguments":{"name":"rede","workflow":"rede","repository":"catalogo","path":"modulos/rede","version":"v1","inputs":{"habilitado":false,"rotulo":"007"},"outputs":["network_id"]}}
```

3. **Confira o contrato.** Compare o rascunho com `kubectl-iacstack generate workflow` e rode `contract validate` e `contract test` no exemplo público. O gerador usa PVC. Passe o mesmo digest ao CLI com `--runner-image`. Sem imagem cadastrada a geração retorna `Unsupported`. Ansible e scripts têm guias de adaptação manual. O preset de política exige `-runner-gate-v121` e não foi executado no laboratório. A equipe escolhe runner, identidade, armazenamento, política, GitOps e topologia. O CLI valida o workflow. O rascunho IaCStack cobre uma parte do schema e exige revisão da admissão, dependências e compatibilidade do módulo. Use `compare_drafts` para conferir mudanças de campos. O modo padrão é OnDemand com Retain. Continuous pode iniciar execução na primeira sincronização.
4. **Conecte um processo separado.** Use o perfil de leitura acima com kubeconfig estático explícito. Consulte `get_stack_status`, `get_stack_dependencies` e `list_requests` por tipo. Para valores públicos, permita UID, chaves e valores exatos. Dados antigos, ausentes ou fora da autorização ficam ocultos. `executionData` é apenas informativo. Consulte o [guia local](local.md#uso-local-em-português) para configurar o assinante independente.
5. **Revise uma operação de cada vez.** A tabela acima separa RunRequest, slot, RetryRequest e CheckRequest. Verifique instalação, alvo, permissões e pré-condições. Sem isolamento do assinante, mantenha operações desativadas. Confirme em até dois minutos e acompanhe o mesmo UID. Se o encerramento for incerto, preserve a incerteza. Nunca repita o pedido com outro nome para recuperar a resposta.
6. **Revise o feedback.** `draft_feedback` sugere uma hipótese a partir do sintoma. Revise a versão, o comportamento esperado, o resultado observado e apenas evidências públicas. Edite localmente ou cancele. Nenhum envio é automático. Cada divulgação exige consentimento específico e a triagem continua humana.
