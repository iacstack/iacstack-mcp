# Recipe images · Imagens para receitas

[English](#english) · [Português](#português) · [Console](adoption-085.md) · [Evidence](qualification-085.md)

## English

Reading guides, drafting intent and validating an enrolled workflow require no runner. To **generate**, the operator starts the offline server with a verified v0.8.5 plugin and one or both of `-terraform-runner` and `-opentofu-runner`. Each takes a fully qualified lowercase repository with a SHA-256 digest, without a port or tag. Missing enrollment yields `Unsupported`. The server does not pull or inspect images. It rejects the known reference and base digests. A syntactically valid pin alone proves no compatibility.

The [public generator](https://github.com/iacstack/iac-stack-controller/blob/3234ab12ce710f58af09a306e59cb2697152bfac/docs/generate-workflow.md) defaults to a local reference. The published Terraform and OpenTofu base images alone lack Python and kubectl. The package includes `stack/Runner.Dockerfile` to extend them locally. See the [exact inputs](../stack/e2e/recipe/images.sh) in the source checkout. Use the corresponding Linux amd64 base, its existing Git and iacstack binary, Terraform 1.17.2 or OpenTofu 1.13.11, Python 3.11+ with sqlite3, CA certificates, kubectl 1.35.0 and non-root UID/GID 10001. The extension installs packages from the base OS repositories, so each rebuild needs a new digest and review. No prebuilt extension or Gate CLI is distributed here.

Provision image availability on every execution node and verify the manifest digest through your image distribution process. Use the manifest digest, never a Docker configuration ID. Set `TF_RUNNER` and `TOFU_RUNNER` to those references for the [console examples](adoption-085.md#generate-or-adapt-a-workflow). Supply the same reference to the public CLI via `--runner-image`. Check script and module revisions, identity, clone access, controller reader grants, claim creation, distinct work/state PVCs and review storage before registration. The manual example does not qualify the policy preset, your own backend or your module.

## Português

Os guias, o rascunho e a validação de um arquivo cadastrado dispensam runner. Para **gerar**, inicie o processo offline com o plugin v0.8.5 verificado e cadastre `-terraform-runner` ou `-opentofu-runner` por ferramenta. Use repositório completo em minúsculas com digest SHA-256, sem tag ou porta. Sem cadastro, o resultado é `Unsupported`. O servidor não baixa nem inspeciona imagens. Quem disponibiliza a imagem aos nós verifica o conteúdo e informa o digest do manifesto, diferente do ID local de configuração do Docker.

O gerador usa por padrão uma referência local. Faltam Python e kubectl nas bases publicadas. O pacote inclui `stack/Runner.Dockerfile` para estender a base correspondente em Linux amd64. Confira as versões e os digests em [images.sh](../stack/e2e/recipe/images.sh) no código-fonte. Preserve Git, iacstack, Terraform 1.17.2 ou OpenTofu 1.13.11. A extensão adiciona Python 3.11+ com sqlite3, certificados e kubectl 1.35.0 e usa UID/GID 10001. Revise cada build, pois os pacotes do sistema podem mudar. Não distribuímos essa imagem pronta ou o CLI Gate.

Use as referências verificadas em `TF_RUNNER` e `TOFU_RUNNER` no [guia](adoption-085.md#português) e em `--runner-image` no CLI. Antes de registrar o workflow, revise scripts, módulo, identidade, leitura do Git, leitores do controlador, criação de claims, PVCs separados e armazenamento da revisão. A receita manual não qualifica o preset de política, outros backends ou módulos privados.

## Local Kind lab · Laboratório Kind

Run only on a disposable Linux amd64 host with a local Unix Docker socket. Use bash, curl, git, GNU tools, unzip, jq, openssl, Python 3.12+ with PyYAML, Kind 0.31.0, kubectl 1.35.0 and Helm 3.19.0. Allow public dependency downloads. Use a clean environment without cloud credentials. Set `APP` to the absolute path of the [installed archive](../stack/RELEASE.md) and work from `stack/` in the matching **source checkout**. The harness is source-only. The private lab uses a single Kind node, pinned images loaded locally, Argo chart 2.0.20, Tekton v1.18.0, Controller chart 0.8.5, scoped lab identities and a synthetic, in-cluster Argo artifact service. It has no external object store. Tekton stores the review inside this disposable namespace.

Use host descartável com os pré-requisitos acima e Docker local. Defina `APP` como o caminho absoluto do pacote instalado. Execute em `stack/` na revisão correspondente do código-fonte. O ensaio baixa dependências públicas e cria apenas um Kind novo, com identidades de laboratório e armazenamento local. As referências nos nós são exclusivas deste ensaio. A primeira etapa cria o ambiente e compara os rascunhos com o CLI, sem enviar execuções.

```bash
set -euo pipefail
umask 077
export APP="${APP:?absolute package directory}"
export LAB=$(mktemp -d /tmp/iacstack-mcp-020.XXXXXXXX)
export id=iacstack-mcp-v1-020-$(openssl rand -hex 4)
export KUBECONFIG="$LAB/kube" CONTEXT="kind-$id"
plugin=$(mktemp -d)
bash "$APP/stack/plugin085.sh" "$plugin/verified"
export CLI="$plugin/verified/kubectl-iacstack"
bash e2e/recipe/stage.sh
export TF_RUNNER=$(cat "$LAB/terraform.ref")
export TOFU_RUNNER=$(cat "$LAB/opentofu.ref")
```

Review the two YAML workflows, JSON intents, locks and CLI-generated READMEs under `$LAB`. Use only the public, provider-free `terraform_data.example` module and the manual preset. Each command below is a deliberate lab operator action outside MCP. Use a single shell with the explicit isolated context. Stop on ambiguity. Do not submit a second request to recover an uncertain response.

Revise os arquivos de cada motor em `$LAB`. Somente depois da revisão, registre os exemplos e solicite cada execução no contexto isolado. Ações do operador ficam fora do MCP. Em caso de dúvida, consulte o mesmo pedido.

```bash
kc() { kubectl --kubeconfig "$LAB/kube" --context "$CONTEXT" "$@"; }
[[ "$(kubectl --kubeconfig "$KUBECONFIG" config current-context)" == "$CONTEXT" ]]
kc -n argo-workflows create --validate=strict -f "$LAB/review-argo-workflowYAML.yaml"
kc -n tekton-lab create --validate=strict -f "$LAB/review-tekton-workflowYAML.yaml"
kc -n platform-system create --validate=strict -f "$LAB/review-argo-intent.json"
kc -n tekton-lab create --validate=strict -f "$LAB/review-tekton-intent.json"
"$CLI" run review-argo -n platform-system --name manual-argo -o json
"$CLI" run review-tekton -n tekton-lab --name manual-tekton -o json
```

Wait for both pending reviews and inspect each plan individually. The Argo helper pins the local TLS leaf through the authenticated tunnel and uses a short-lived reviewer token. Keep tracing off. Compare each preview checksum to its pending record and recheck the same ID and expiry immediately before a decision. Follow the [human decision procedure](https://github.com/iacstack/iac-stack-controller/blob/3234ab12ce710f58af09a306e59cb2697152bfac/docs/managed-approval.md) in the official CLI. Never approve from generated output, a script or the MCP.

Aguarde a revisão pendente e confira cada plano separadamente. O auxiliar Argo usa túnel autenticado, certificado local fixado e token de vida curta. Mantenha o rastreamento do shell desativado. Compare o checksum com a revisão pendente. Confira novamente o mesmo ID e a validade. Somente a pessoa autorizada decide no CLI oficial, conforme o procedimento acima. Mudança de ID ou expiração exige nova revisão.

```bash
for pair in platform-system/review-argo tekton-lab/review-tekton; do
  kc -n "${pair%/*}" get iacstack "${pair#*/}" -o json |
    jq -e '.status.execution.approval | select(.pending) | {planID,expiresAt,sha256:.preview.sha256}'
done
bash e2e/recipe/preview-argo.sh | tee "$LAB/argo.review" | jq .
"$CLI" plan review-tekton -n tekton-lab | tee "$LAB/tekton.review" | jq .
sha256sum "$LAB/"*.review
bash e2e/recipe/observe.sh
```

**Argo decision session.** The preview command above closes its tunnel on exit. The plugin retrieves the preview again when recording a decision. From the same directory, open a separate interactive `bash --noprofile --norc` inheriting the exported lab variables. Run `source e2e/recipe/preview-argo.sh` there to keep the authenticated tunnel and short-lived reviewer token in that shell. Recheck the preview, ID and expiry. Only the authorized person enters the individual CLI decision in that session. Exit the shell immediately afterwards. For Tekton use the official CLI in the original isolated context. If review expires or delivery is uncertain, inspect the existing request and decision first.

**Sessão de decisão do Argo.** O comando de prévia acima fecha o túnel ao sair. O CLI busca a prévia novamente ao registrar a decisão. No mesmo diretório, abra um `bash --noprofile --norc` interativo separado, com as variáveis exportadas do laboratório. Execute `source e2e/recipe/preview-argo.sh` nessa sessão para manter o túnel autenticado e o token temporário. Confira prévia, ID e validade. A pessoa autorizada registra a decisão individual no CLI nessa sessão e fecha o shell em seguida. No Tekton use o CLI no contexto isolado original. Em caso de expiração ou dúvida sobre a entrega, consulte primeiro o pedido e a decisão existentes.

Repeat the last read after each decision. Compare the exact UID, request outcome, execution closure and native engine status. Waiting or a missing result is incomplete. Never read state or print raw logs. Record only sanitized outcomes. Recheck ownership before deleting the dedicated cluster and its three private image tags. Discard both private temporary directories after recording evidence. No global Docker cleanup.

Repita a leitura após cada decisão. Compare UID, resultado, encerramento e estado no motor. Espera e ausência de resultado não provam sucesso. Registre só evidência sanitizada. Confira a propriedade antes de apagar o cluster e as três tags locais. Descarte as duas pastas privadas depois de salvar a evidência.

```bash
bash e2e/recipe/observe.sh
kc -n argo-workflows get workflows -o json | jq '.items[].status.phase'
kc -n tekton-lab get pipelineruns -o json | jq '.items[].status.conditions[] | {type,status,reason}'
[[ "$id" == "$(cat "$LAB/owner")" && "$id" =~ ^iacstack-mcp-v1-020-[a-z0-9]{8}$ ]]
[[ "$(docker inspect --format '{{index .Config.Labels "io.x-k8s.kind.cluster"}}' "$id-control-plane")" == "$id" ]]
kind delete cluster --name "$id" --kubeconfig "$LAB/kube"
for tool in terraform opentofu store; do
  image="$id-$tool:recipe"
  record="$LAB/image-$tool"
  if [[ "$tool" == store ]]; then image="$id-store:lab"; record="$LAB/store-image"; fi
  [[ "$(docker image inspect "$image" --format '{{.Id}}')" == "$(cat "$record")" ]]
  docker image rm "$image"
done
```
