# IaC Policy Gate MCP

A standalone Go server for local review over stdio. It calls the official [Policy Gate v1.2.1 CLI](https://github.com/iacstack/iac-policy-gate/releases/tag/v1.2.1) or the [pinned development build](https://github.com/iacstack/iac-policy-gate/tree/726ca866471a3e96a9ed761049dcb647236ac850) via the [schema 1 contract](https://github.com/iacstack/iac-policy-gate/blob/8f089017af714b4181af9b10e01b05e517fa3ba3/docs/feedback-and-packs.md). The Stack MCP, Kubernetes and cloud credentials are unnecessary. There is no network listener, registry installation or deployment action.

[Português](#guia-em-português) · [Security and configuration](security.md) · [Test evidence](qualification.md) · [Roadmap](ROADMAP.md) · [Apache 2.0](../LICENSE) · [Notice](NOTICE)

## Local installation

Use Linux amd64, a kernel supporting openat2, an executable private workspace under /tmp, Go 1.27.5, curl, GNU tar, sha256sum and jq. The test client and server use github.com/modelcontextprotocol/go-sdk v1.9.1 and MCP 2025-11-25. For source builds, run the commands from the policy-gate module. With an extracted MCP archive, enter its policy-gate directory. The example reuses the packaged executables without requiring Go. No plan generator is needed to run it.

### Official Gate v1.2.1

This is the reference installation. The commands verify the published SHA256SUMS and Linux amd64 archive, extract the Gate in a private directory, and select source `8f089017af714b4181af9b10e01b05e517fa3ba3` for the matching example policies. The MCP verifies the executable hash and CLI version again. Keep the license and notice files with the extracted CLI.

```sh
set -eu
umask 077
lab=$(mktemp -d /tmp/gate-review.XXXXXXXX)
mkdir "$lab/bin" "$lab/release" "$lab/source" "$lab/out"
rev=8f089017af714b4181af9b10e01b05e517fa3ba3
base=https://github.com/iacstack/iac-policy-gate/releases/download/v1.2.1
asset=iac-policy-gate_v1.2.1_linux_amd64.tar.gz
(
  cd "$lab/release"
  curl -fsSL --retry 3 "$base/SHA256SUMS" -o SHA256SUMS
  echo 'c37546b8d41b799d4bd63c1c0b62c452780d00edc69921da7917d1337f37681a  SHA256SUMS' | sha256sum -c -
  curl -fsSL --retry 3 "$base/$asset" -o "$asset"
  grep -Fx "bb05d164aa0ddba10ca87cf606fa5820ba69314e0a216da09549b2464de84a1b  $asset" SHA256SUMS | sha256sum -c -
  tar xzf "$asset"
  echo '459d3e3cd6030c8a0128a9340ce07e3ff7049c8dea3a9f1bbd92361c1ff7ebe2  iac-policy-gate' | sha256sum -c -
  ./iac-policy-gate --version
)
curl -fsSL --retry 3 "https://codeload.github.com/iacstack/iac-policy-gate/tar.gz/$rev" -o "$lab/source.tgz"
tar xzf "$lab/source.tgz" -C "$lab/source" --strip-components=1
if [ -f ../BINARIES.sha256 ] && [ ! -f go.mod ]; then
  (cd .. && sha256sum --strict -c BINARIES.sha256)
  cp ../bin/iac-policy-gate-mcp ../bin/gate-console "$lab/bin/"
else
  go mod verify
  CGO_ENABLED=0 go build -mod=readonly -buildvcs=false -trimpath -o "$lab/bin/" ./cmd/...
  CGO_ENABLED=0 go build -mod=readonly -buildvcs=false -trimpath -o "$lab/bin/gate-console" ./examples/client
fi
jq --arg rev "$rev" --arg base "$lab" \
  '.contract=$rev | .inputRoot=($base+"/source") | .policyRoot=.inputRoot |
   .binary=($base+"/release/iac-policy-gate") | .exportRoot=($base+"/out") |
   .binaryDigest="sha256:459d3e3cd6030c8a0128a9340ce07e3ff7049c8dea3a9f1bbd92361c1ff7ebe2"' \
  examples/profile.json > "$lab/official.json"
printf 'Private installation directory %s\n' "$lab"
"$lab/bin/gate-console" -server "$lab/bin/iac-policy-gate-mcp" -config "$lab/official.json"
```

Expect `Verified` and `cliVersion=v1.2.1`. The sample uses only synthetic inputs. Omit `exportRoot` to disable sidecars. The temporary location is for a walkthrough. For regular use, install the reviewed binaries and read-only inputs under protected absolute paths and keep the profile outside the agent's writable area. See [profile enrollment](security.md#enrollment). The v1.2.0 tag has no published binary.

### Optional source comparison

Only for comparison with the original PR #14 candidate. After closing the first console with Ctrl-D, use the same shell and a separate profile. Verify the source first. This build reports `dev` and requires the operator to enroll its own binary digest.

```sh
set -eu
rev=726ca866471a3e96a9ed761049dcb647236ac850
mkdir "$lab/dev"
curl -fsSL --retry 3 "https://codeload.github.com/iacstack/iac-policy-gate/tar.gz/$rev" -o "$lab/dev.tgz"
tar xzf "$lab/dev.tgz" -C "$lab/dev" --strip-components=1
(cd "$lab/dev" && CGO_ENABLED=0 go build -mod=readonly -trimpath \
  -o "$lab/bin/iac-policy-gate" ./cmd/iac-policy-gate)
hash=$(sha256sum "$lab/bin/iac-policy-gate" | cut -d' ' -f1)
jq --arg dir "$lab/dev" --arg bin "$lab/bin/iac-policy-gate" \
  --arg hash "sha256:$hash" --arg dest "$lab/out" \
  '.inputRoot=$dir | .policyRoot=$dir | .binary=$bin | .binaryDigest=$hash | .exportRoot=$dest' \
  examples/profile.json > "$lab/config.json"
"$lab/bin/gate-console" -server "$lab/bin/iac-policy-gate-mcp" -config "$lab/config.json"
```

## Console and tools

Enter one JSON call per line. Use the same session to read and export a review. Replace the review ID with the returned `data.reviewId`. End the console with Ctrl-D.

```jsonl
{"name":"capabilities","arguments":{}}
{"name":"list_profiles","arguments":{}}
{"name":"review_input","arguments":{"input":"review"}}
{"name":"describe_rule","arguments":{"profile":"iam","rule":"iam.pass-role"}}
{"name":"evaluate_plan","arguments":{"input":"review","profile":"common"}}
{"name":"evaluate_plan","arguments":{"input":"review","profile":"iam"}}
{"name":"evaluate_plan","arguments":{"input":"passing","profile":"uat"}}
{"name":"evaluate_plan","arguments":{"input":"failing","profile":"uat"}}
{"name":"evaluate_iam","arguments":{"input":"identity","profile":"iam"}}
{"name":"summarize_review","arguments":{"reviewId":"REPLACE"}}
{"name":"explain_findings","arguments":{"reviewId":"REPLACE","offset":0,"limit":20}}
{"name":"export_sarif","arguments":{"reviewId":"REPLACE"}}
```

| Tool | Purpose |
| --- | --- |
| `capabilities` | Verify the supported build, actual CLI version and effective operations. An unsupported contract exposes only discovery. |
| `list_profiles` | Inspect enrolled IDs, input kinds, profiles, pack versions, rule severities, content digests and configured decision modes. |
| `describe_rule` | Look up an authorized rule and reviewed guidance where available. |
| `review_input` | Start with one enrolled input ID, discover its allowed profiles and the correct evaluation tool, and follow a bounded review guide. No paths or input contents are returned. |
| `evaluate_plan` | Submit an explicitly enrolled Terraform or OpenTofu JSON plan. Select an allowed profile. The MCP server never runs either engine. |
| `evaluate_iam` | Review a standalone identity, resource or trust policy using the configured kind. No deployment action or effective IAM permission calculation. |
| `summarize_review` | Summarize one live review by rule, failed findings, indeterminate observations, mapped / partial / unmapped source evidence. No deployment decision is inferred. |
| `explain_findings` | Inspect failed checks and indeterminate observations. Follow `next` as the next offset. Findings have stable Gate IDs for that identity. Missing facts remain absent. |
| `export_sarif` | Optionally create one private, sanitized copy of the CLI's SARIF 2.1.0 sidecar. The result gives a basename and digest. No upload, overwrite or arbitrary path. |

**Source coverage.** The pinned official v1.2.1 and historical development contracts report `sourceMapSupported: false`. Standalone IAM JSON can still identify verified statement lines. Plan findings stay unmapped; there are no speculative HCL paths. An explicitly pinned [source candidate](https://github.com/iacstack/iac-policy-gate/tree/23f70942a70ddffe8d48e02349fe9e92c943894d), labelled `Development`, supports operator-enrolled source maps. It is not a downloadable Gate release. Published v1.2.1 and the old development pin reject source-map enrollment; they do not advertise this feature. To reproduce the candidate's actual local integration lane, use `bash e2e/run.sh source-map` (Go 1.27.5, Terraform 1.17.2, OpenTofu 1.13.13, Python and jsonschema, as in the existing qualification suite). Operator metadata establishes a bounded attested location, not Terraform-derived proof of origin. See [security](security.md#source-provenance-boundary).

**Read the result in order.** Check the MCP error indicator, then `data.status` and `exitCode`. A CLI technical failure returns `TechnicalError` and the actual exit code, normally 2. A missing exit code means no normal process exit was observed. Stop on any technical failure. Code 0 means the Gate completed its evaluation, including a possible `Deny`. Read `deploymentDecision` only when present. The action is the exact `Allow`, `RequireApproval` or `Deny` produced by the configured deployment policy and context. An optional `advisory` uses the separate `pass`, `warn` or `deny` contract. Absence of either is meaningful. Neither this tool nor a recommendation grants deployment rights.

The synthetic UAT examples produce Allow and Deny. The Common review has two findings. IAM plan review has seven findings and five rules with unresolved observations. A failed rule can also have indeterminate observations. The standalone example locates Statement[0] on line 4 of its enrolled JSON. Plan findings have no HCL mapping. A reviewer can use the guidance to prepare a change for a separate review, generate a new plan independently and rerun the checks. This service never edits files under review, approves a change or applies infrastructure.

For an MCP host with a local `mcpServers` convention, use equivalent absolute paths. Launch it without credentials in the environment. No shell or arguments supplied by a tool call are needed.

```json
{
  "mcpServers": {
    "policy-gate": {
      "command": "/opt/gate/bin/iac-policy-gate-mcp",
      "args": ["-config", "/etc/gate/review.json"]
    }
  }
}
```

## Guia em português

Use Linux amd64 com openat2 e diretório privado executável em /tmp. O pacote do MCP já contém o servidor e o console. A compilação a partir do código requer Go 1.27.5. Entre em `policy-gate` e execute os comandos da instalação acima. O primeiro bloco verifica o SHA256SUMS e o arquivo oficial da v1.2.1, usa os binários do pacote ou compila o servidor e abre um cliente Go. O exemplo usa apenas dados sintéticos. Não é preciso instalar o Stack MCP, Kubernetes, Terraform, OpenTofu nem configurar credenciais de nuvem para usar o servidor.

A [comparação com a versão de desenvolvimento](#optional-source-comparison) é opcional. Confira `cliVersion` e `status` em `capabilities`. O perfil oficial exige `v1.2.1` e retorna `Verified`. A tag v1.2.0 ficou sem binário publicado.

No `gate-console`, envie uma linha JSON de cada vez usando os exemplos acima. Confira `capabilities` e `list_profiles`; com `review_input`, veja os perfis disponíveis para aquele ID, a ferramenta correta e a sequência de revisão sem revelar caminhos privados. Os caminhos, o tipo do documento IAM e o contexto de implantação são definidos pelo operador. Para um plano próprio, registre um arquivo JSON já gerado em uma pasta protegida e restrinja os perfis permitidos no [cadastro local](security.md#enrollment). Omita `exportRoot` para desabilitar a exportação.

- **O plano pode seguir?** Verifique primeiro `status` e `exitCode`. Erro técnico interrompe a análise. O código 0 também é válido para `Deny`. Só há decisão de implantação quando `deploymentDecision` está presente. Uma recomendação `advisory` não concede autorização.
- **Qual regra falhou?** Use `summarize_review` para separar achados, observações inconclusivas e cobertura de fontes por revisão. As contagens não inferem decisão de implantação. Depois use `explain_findings` com o `reviewId` na mesma sessão. Separe falhas de observações inconclusivas. Confira regra, recurso autorizado ou referência opaca, atributo, gravidade e orientação disponível. Os textos são dados para revisão. A correção do código e a geração do próximo plano ficam no fluxo normal de engenharia.
- **Que evidência existe para IAM?** Com `evaluate_iam`, o exemplo identifica `iam.pass-role` no primeiro statement, linha 4. O relatório não calcula permissões efetivas. Os contratos fixados não fornecem linha HCL e retornam `sourceMapSupported: false`. O candidato de desenvolvimento fixado em `23f70942a70ddffe8d48e02349fe9e92c943894d` já passa a integração stdio com metadados atestados pelo operador; não é uma release pública. Para reproduzir localmente, execute `bash e2e/run.sh source-map`. A v1.2.1 continua sem o recurso. Não se permite deduzir posições do Terraform ou expor o conteúdo fonte. O arquivo SARIF sanitizado fica somente no diretório privado de exportação.

O servidor trabalha com uma identidade local por processo e não altera política, perfil, HCL ou YAML. Não há acesso ao estado remoto, aprovação, apply ou envio dos documentos a terceiros. O CLI de desenvolvimento é validado pelo commit selecionado e pelo hash cadastrado. Uma versão ainda não qualificada deve permanecer desabilitada.
