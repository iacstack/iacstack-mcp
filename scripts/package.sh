#!/usr/bin/env bash
# Run in a clean checkout. The destination must be new and outside the source tree.
set -euo pipefail
umask 022
cd "$(dirname "$0")/.."
root=$PWD
bash scripts/version.sh check
modules=(stack policy-gate)
channel=joint
if [[ $# == 3 && "$2" == --local-component && ( "$3" == stack || "$3" == policy-gate ) ]]; then
  modules=("$3")
  channel=local-development
elif [[ $# == 2 && "$2" == --release-stack ]]; then
  modules=(stack)
  channel=stack-release
  # Stack 0.2.0 is immutable and already published. The ordinary package
  # regression still builds only the Stack archive; Gate is independently versioned.
  [[ $(bash scripts/version.sh print stack) == 0.2.0 && $(bash scripts/version.sh print policy-gate) == 0.2.0 ]]
elif [[ $# == 2 && "$2" == --release-gate ]]; then
  modules=(policy-gate)
  channel=gate-release
  [[ $(bash scripts/version.sh print stack) == 0.2.0 && $(bash scripts/version.sh print policy-gate) == 0.2.0 ]]
  # Refuse release-channel bytes until the reviewed public upstream identity is
  # present. The workflow also verifies the actual published CLI and installed MCP.
  python3 -B scripts/gate_release_guard.py manifest policy-gate/release-upstream.json >/dev/null
elif [[ $# == 1 ]]; then
  # Never label divergent binaries with the same repository release version.
  joint=$(bash scripts/version.sh print)
  for module in "${modules[@]}"; do
    component=$(bash scripts/version.sh print "$module")
    if [[ "$component" != "$joint" ]]; then
      echo "Joint packaging requires matching component versions." >&2
      exit 1
    fi
  done
else
  exit 2
fi
[[ "$1" = /* && ! -e "$1" && "$1" != "$root"/* ]]
[[ $(uname -sm) == 'Linux x86_64' ]]
export GOTOOLCHAIN=local CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1 GOWORK=off GOFLAGS="" GOEXPERIMENT=""
[[ $(go env GOVERSION) == go1.27.5 ]]
[[ -z $(git status --porcelain --untracked-files=normal) ]]
rev=$(git rev-parse --verify HEAD)
tree=$(git rev-parse "$rev^{tree}")
mkdir "$1"
dist=$(realpath "$1")
work=$(mktemp -d /tmp/mcp-package.XXXXXXXX)
cleanup() {
  if [[ "$work" == /tmp/mcp-package.???????? && ! -L "$work" ]]; then rm -rf -- "$work"; fi
}
trap cleanup EXIT
# Stage exclusively from tracked files at the specified revision.
mkdir "$work/src"
git archive "$rev" | tar xf - -C "$work/src"
cd "$work/src"
for module in "${modules[@]}"; do
  version="v$(bash scripts/version.sh print "$module")"
  case $module in
    stack) server=iacstack-mcp; console=stack-console ;;
    policy-gate) server=iac-policy-gate-mcp; console=gate-console ;;
  esac
  name="${server}_${version}_linux_amd64"
  stage="$work/$name"
  mkdir -p "$stage/bin" "$stage/$module"
  cp LICENSE "$stage/"
  if [[ "$channel" == local-development ]]; then
    printf '%s %s local development build only. Not qualified for distribution.\n' "$server" "$version" > "$stage/DEVELOPMENT.txt"
    printf '%s\n' "${version#v}" > "$stage/$module/VERSION"
  elif [[ "$channel" == stack-release ]]; then
    cp stack/RELEASE.md "$stage/"
    cp stack/VERSION "$stage/stack/"
    cp stack/e2e/recipe/Dockerfile "$stage/stack/Runner.Dockerfile"
    cp stack/e2e/plugin085.sh "$stage/stack/"
  elif [[ "$channel" == gate-release ]]; then
    cp policy-gate/RELEASE.md "$stage/"
    cp policy-gate/{VERSION,release-upstream.json} "$stage/policy-gate/"
  else
    cp RELEASE.md "$stage/"
  fi
  cp "$module/README.md" "$stage/$module/"
  if [[ $module == stack ]]; then
    cp -R docs "$stage/"
    # ADRs describe the repository and link to both modules; keep them in Git.
    rm -rf "$stage/docs/adr"
    rm -f "$stage/docs/architecture.md" "$stage/docs/ci-cd.md" "$stage/docs/eks-lab.md"
    cp ROADMAP.md "$stage/"
  else
    cp policy-gate/{NOTICE,security.md,qualification.md,ROADMAP.md,evidence.txt} "$stage/policy-gate/"
    mkdir "$stage/policy-gate/examples"
    cp policy-gate/examples/profile.json "$stage/policy-gate/examples/"
  fi
  printf 'server=%s\nversion=%s\ncommit=%s\nplatform=linux/amd64\n' "$server" "$version" "$rev" > "$stage/BUILD"
  if [[ "$channel" != joint ]]; then
    printf 'component=%s\ntree=%s\nchannel=%s\n' "$module" "$tree" "$channel" >> "$stage/BUILD"
  fi
  (
    cd "$module"
    go mod verify
    go build -mod=readonly -buildvcs=false -trimpath -o "$stage/bin/" ./cmd/...
    go build -mod=readonly -buildvcs=false -trimpath -o "$stage/bin/$console" ./examples/client
    python3 ../scripts/notices.py "$stage/THIRD_PARTY_NOTICES.txt"
  )
  (
    cd "$stage"
    sha256sum bin/* | tee BINARIES.sha256
    find . -type d -exec chmod 0755 {} +
    find . -type f -exec chmod 0644 {} +
    chmod 0755 bin/*
  )
  LC_ALL=C tar --format=gnu --sort=name --mtime=@0 --owner=0 --group=0 --numeric-owner \
    -C "$work" -cf - "$name" | gzip -n > "$dist/$name.tar.gz"
done
(cd "$dist" && sha256sum ./*.tar.gz | sed 's|  \./|  |' > SHA256SUMS && sha256sum --strict -c SHA256SUMS)
