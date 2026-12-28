# Build and release controls

Use a clean checkout on Linux amd64 with Git, Go 1.27.5, Bash, GNU coreutils, GNU tar, gzip, curl and Python 3.11+. The build uses only tracked files from HEAD. Each archive has notices for linked package trees and the Go distribution. The Gate CLI and upstream policies stay separate.

## Local Stack development

Root VERSION preserves the historical joint v0.1.0. Stack and Gate use stack/VERSION and policy-gate/VERSION respectively. Run `bash scripts/version.sh generate stack` after an approved Stack version change and commit the generated constant before packaging. See [ADR 0009](../docs/adr/0009-local-component-versions.md).

```sh
bash scripts/version.sh check
bash scripts/version.sh print stack
bash scripts/version.sh print policy-gate
python3 -B -m unittest discover -s scripts -p test_component_versions.py
out=$(mktemp -d)
bash scripts/package.sh "$out/stack" --local-component stack
python3 -I scripts/smoke_stack_local.py "$out/stack"
```

Use Python 3.12+ for the local smoke (tar extraction filters). The local selector accepts one module per new directory. The Stack smoke reads capabilities using offline discovery. It provides no live Controller evidence. Keep these archives private and outside distribution.

## Stack 0.2.0 release contract

From a clean checkout run the same offline package checks as Actions. Local results only establish reproducibility. See [ADR 0010](../docs/adr/0010-stack-release.md) for the two allowed assets and [the release runbook](../docs/ci-cd.md) for main staging, installed checks, manual qualification and G2.

```sh
out=$(mktemp -d)
bash stack/e2e/plugin085.sh "$out/plugin"
bash scripts/package.sh "$out/dist" --release-stack
python3 -B scripts/release_guard.py stack-archives "$out/dist" 0.2.0
python3 -B scripts/smoke_stack_local.py "$out/dist" "$out/plugin/kubectl-iacstack" --release-stack
```

## Historical joint release contract

Joint packaging requires identical versions. It remains blocked for differing versions.

```sh
out=$(mktemp -d)
bash scripts/package.sh "$out/dist"
bash scripts/smoke.sh "$out/dist"
```

These commands are for development and independent reproduction only; they are not the publication path. The smoke test executes both packaged clients and servers. Stack discovery uses a deliberately unavailable loopback address with a synthetic identity. Gate uses the checksummed v1.2.1 executable and synthetic inputs from its matching source archive. For a local repeat, append the absolute paths to a previously verified Gate executable and its matching source directory. The smoke test checks the binary digest again. Run the separate live Kind qualification before promotion.

1. Review the two component commits and integrated changes. Check both CI workflows, the package job and the live qualification record. Confirm that the controller SHA still matches the intended contract and repeat affected paths after any product change. Keep the original candidate refs.
2. After approval, integrate without rewriting the reviewed commits. Verify that the reviewed source tree and the merged tree match. Require successful main push runs for Stack, Policy Gate MCP and MCP packages on the same SHA.
3. See [CI/CD](../docs/ci-cd.md) for exact candidate IDs, staged hash approval and released Kind qualification. All PRs and main pushes build/test; only an unreleased main version stages its immutable Actions artifact. A manual staging run is a fallback after artifact expiry/loss, never the normal second build. After G2, dispatch **MCP packages** from main with `publish=true`, reviewed SHA, exact package run/artifact IDs, Kind run and approved SHA256SUMS digest. This job does not rebuild; it promotes the previously tested bytes with the workflow token and verifies each draft asset. A retry with identical approved bytes may resume the same matching draft; otherwise stop for review. Never force a tag or overwrite an existing release.
4. Verify the public tag, Latest status, SHA256SUMS, both archives, extracted BUILD and real installed consoles again. Record the release URL, revision, run and hashes. No registry, marketplace or extra site is involved.

**Em português** — Os comandos acima geram e verificam pacotes locais. A publicação é manual e exige autorização, homologação do código revisado, CI dos dois servidores e do empacotamento no mesmo SHA da main. Confira o contrato do controller antes de divulgar compatibilidade. Valide os arquivos públicos e a indicação Latest. Preserve as referências originais e investigue qualquer falha antes de retomar.


## Proposed independent Gate 0.2.0 release

See [draft ADR 0011](../docs/adr/0011-gate-independent-release.md). The Gate-only workflow is separate from Stack. Before the new Gate official upstream release is available, test a private development package only:

```sh
out=$(mktemp -d)
bash scripts/package.sh "$out/dist" --local-component policy-gate
python3 -B scripts/inspect_gate_package.py "$out/dist" "$out/extract" "$(git rev-parse HEAD)" "$(git rev-parse HEAD^{tree})" local-development
```

No release channel is allowed without the reviewed upstream manifest, actual downloadable upstream CLI and installed qualification. The planned tag `gate-v0.2.0` is not repository-wide Latest. Obtain separate exact G2 on the immutable Gate-only artifact before manual promotion. This change does not republish or modify either existing tag.
