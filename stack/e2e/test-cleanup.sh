#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
source_path="$PWD/cleanup.sh"
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
for outcome in original cleanup success; do
  set +e
  (
    set -euo pipefail
    cd "$work"
    LAB="$PWD/.kind-lab.12345678"
    mkdir -p "$LAB"
    id=kind-owned
    KUBECONFIG="$LAB/config"
    created=true; built=true; managerBuilt=true
    image=kind-owned:day2; controller=kind-owned:manager
    kind() {
      if [[ "$1" == delete ]]; then
        echo cluster >> "$work/$outcome"
        [[ "$outcome" != cleanup ]]
      else
        echo unrelated
      fi
    }
    docker() {
      case "$1 ${2:-}" in
        "info ") return 0 ;;
        "image inspect") ! grep -Fxq "$3" "$work/$outcome" 2>/dev/null ;;
        "image rm") echo "$3" >> "$work/$outcome" ;;
        *) return 1 ;;
      esac
    }
    source "$source_path"
    trap cleanup_kind_lab EXIT
    if [[ "$outcome" == original ]]; then exit 17; fi
  )
  code=$?
  set -e
  case "$outcome" in original) [[ "$code" == 17 ]];; cleanup) [[ "$code" == 1 ]];; success) [[ "$code" == 0 ]];; esac
  grep -Fxq cluster "$work/$outcome"
  grep -Fxq kind-owned:day2 "$work/$outcome"
  grep -Fxq kind-owned:manager "$work/$outcome"
  [[ ! -e "$work/.kind-lab.12345678" ]]
done
echo "Scoped cleanup fixture passed"
