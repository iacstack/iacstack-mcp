# Build and release controls

Use a clean checkout on Linux amd64 with Git, Go 1.27.5, Bash, GNU coreutils, GNU tar, gzip, curl and Python 3.11+. The build uses only tracked files from HEAD. VERSION is authoritative; scripts/version.sh check validates generated constants in independently buildable modules. Change only for an approved release. The version constants are tested by both console smoke checks. Each archive has its own notices for linked package trees and the Go distribution. The Gate CLI and upstream policies stay separate.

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
