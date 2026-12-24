#!/usr/bin/env bash
# Source only with a unique lab ID and path. Never delete inferred resources.
cleanup_kind_lab() {
  local original=$? failed=0 clusters
  trap - EXIT
  set +e
  if $created; then
    kind delete cluster --name "$id" --kubeconfig "$KUBECONFIG" || failed=1
    clusters=$(kind get clusters) || failed=1
    if grep -Fxq "$id" <<<"$clusters"; then failed=1; fi
  fi
  if $built || $managerBuilt; then
    docker info >/dev/null 2>&1 || failed=1
  fi
  if $built && docker image inspect "$image" >/dev/null 2>&1; then
    docker image rm "$image" >/dev/null || failed=1
    if docker image inspect "$image" >/dev/null 2>&1; then failed=1; fi
  fi
  if $managerBuilt && docker image inspect "$controller" >/dev/null 2>&1; then
    docker image rm "$controller" >/dev/null || failed=1
    if docker image inspect "$controller" >/dev/null 2>&1; then failed=1; fi
  fi
  if [[ "$LAB" == "$PWD"/.kind-lab.???????? && ! -L "$LAB" ]]; then
    rm -rf -- "$LAB" || failed=1
    [[ ! -e "$LAB" ]] || failed=1
  else
    failed=1
  fi
  if (( failed )); then echo "Scoped Kind cleanup incomplete: $id" >&2; fi
  # Preserve original failure, but do not hide cleanup failure after a pass.
  if (( original )); then exit "$original"; fi
  exit "$failed"
}
