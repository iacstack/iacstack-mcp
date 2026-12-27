#!/usr/bin/env bash
# Only in a private workspace. Do not push any of these images.
set -euo pipefail
: "${LAB:?}" "${id:?}"
[[ "$id" =~ ^iacstack-mcp-v1-020-[a-z0-9]{8}$ && "$(docker context inspect --format '{{(index .Endpoints "docker").Host}}')" == unix://* ]]
[[ -z "${DOCKER_HOST:-}" || "$DOCKER_HOST" == unix://* ]]
mkdir -p "$LAB/build"
cp "$(command -v kubectl)" "$LAB/build/kubectl"
echo "a2e984a18a0c063279d692533031c1eff93a262afcc0afdc517375432d060989  $LAB/build/kubectl" | sha256sum --strict -c -
cp e2e/recipe/Dockerfile "$LAB/build/"
for tool in opentofu terraform; do
  case "$tool" in
    opentofu) revision=f4659b9658e9df58b333130a25ef4a8676ebf6aa68c7784d295dec7c3d95c031; binary=tofu; expected=1.13.11 ;;
    terraform) revision=75dba0271cdd6c5213f84b4d6101a4c389adda82be7e1c24948ea5881042decf; binary=terraform; expected=1.17.2 ;;
  esac
  ref="ghcr.io/iacstack/iacstack-runner-$tool@sha256:$revision"
  docker pull "$ref" > "$LAB/base-$tool.log"
  image="$id-$tool:recipe"
  if docker image inspect "$image" >/dev/null 2>&1; then exit 1; fi
  docker build --build-arg RUNNER_BASE="$ref" -t "$image" "$LAB/build" > "$LAB/build-$tool.log" 2>&1 || { tail -16 "$LAB/build-$tool.log"; exit 1; }
  docker image inspect --format '{{.Id}}' "$image" > "$LAB/image-$tool"
  docker run --rm --network none --entrypoint "$binary" -e CHECKPOINT_DISABLE=1 "$image" version -json | jq -e --arg pin "$expected" '.terraform_version==$pin' >/dev/null
  echo "PASS $tool $expected recipe prerequisites"
done
