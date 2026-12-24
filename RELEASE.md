# IaC Stack MCP and IaC Policy Gate MCP v0.1.0

Two independent local stdio servers for Linux x86-64. Install either one. No server listens on a network port. The archives include the corresponding console, Apache-2.0 license, third-party notices, build revision and internal checksums. No Kubernetes identity, signing key, cloud credential, Gate CLI or policy bundle is included.

| Server | Integration and limits |
| --- | --- |
| `iacstack-mcp` | Controller v0.5.0. Read-only by default. Optional signed OnDemand and reconciliation requests. Manual retry and drift windows are unsupported on v0.5.0. Retry is experimental only for [explicitly pinned development controllers](https://github.com/iacstack/iacstack-mcp/blob/v0.1.0/docs/retry-development.md) including `af0d649836f501a9d2e931a20eec309da84dc689`. |
| `iac-policy-gate-mcp` | [Official Gate v1.2.1](https://github.com/iacstack/iac-policy-gate/releases/tag/v1.2.1), Linux amd64 CLI. Local Terraform and OpenTofu JSON plans, standalone IAM, findings, real deployment decisions where available and optional private SARIF. Requires openat2 and private executable temporary storage. Unknown CLI contracts cannot evaluate. |

## Install

Obtain the selected archive and SHA256SUMS from the same trusted release. Check the release origin and the expected checksum independently. From that directory, set `server` to `iacstack-mcp` or `iac-policy-gate-mcp`, then extract into a fresh private directory. These steps work with a locally qualified pair of files as well.

```sh
set -eu
umask 077
server=iacstack-mcp
file="${server}_v0.1.0_linux_amd64.tar.gz"
grep -Fx "$(sha256sum "$file")" SHA256SUMS | sha256sum --strict -c -
install_dir=$(mktemp -d)
tar xzf "$file" -C "$install_dir"
cd "$install_dir/${file%.tar.gz}"
cat BUILD
sha256sum --strict -c BINARIES.sha256
```

- **Stack** — Follow `docs/local.md` from the extracted root. Supply a dedicated static kubeconfig and a protected profile. Use `bin/stack-console`. Keep `iacstack-confirm` and any signing key on the independent reviewer host. Leave operations off for unverified clients.
- **Gate** — Enter `policy-gate` and follow the official CLI setup in its README. Use `bin/gate-console` from the package root with an enrolled profile. Protect the input producer, policies, CLI and profile from the agent. No Kubernetes access is required.

For persistent use, keep the verified directory under a trusted path outside the agent's control. Isolate each server's permissions. Gate requires no credentials. A decision returned by an evaluator does not approve or deploy anything.

## Instalação e limites

Baixe apenas o pacote escolhido e o SHA256SUMS da mesma origem confiável. Confira a procedência e o hash. No bloco acima, escolha `server=iacstack-mcp` ou `server=iac-policy-gate-mcp`. Extraia o arquivo em diretório novo, valide o commit em BUILD e confira os hashes internos. Os binários para Linux amd64 dispensam compilação. Mantenha a instalação permanente em caminho protegido.

- **Stack** — Siga `docs/local.md`. Informe perfil e kubeconfig estático exclusivos. A leitura é o padrão. O cliente sem confirmação independente deve permanecer sem operações. Na v0.5.0 não há retry delegável. A integração experimental exige um commit do controller explicitamente verificado.
- **Gate** — Entre em `policy-gate` e siga o README para verificar o CLI v1.2.1, instalar os exemplos e cadastrar perfis e entradas. Não use credenciais de nuvem. O Gate não calcula permissões efetivas de IAM nem infere posições HCL. Erro técnico interrompe a análise. A decisão da política não aprova nem executa uma implantação.

Qualification covers local stdio and disposable Kind clusters. AWS, EKS, production deployments and other native platforms are outside the tested scope.
