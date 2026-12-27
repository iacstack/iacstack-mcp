#!/usr/bin/env bash
# Caller supplies a new private directory. Do not install on PATH.
set -euo pipefail
dir="$1"
base=https://github.com/iacstack/iac-stack-controller/releases/download/v0.8.5
zip=kubectl-iacstack-v0.8.5-linux-amd64.zip
mkdir "$dir"
cd "$dir"
for f in kubectl-iacstack-SHA256SUMS "$zip"; do curl --retry 3 -fsSL "$base/$f" -o "$f"; done
echo 'a22a7fae8365341652869f382d793c1aeb8734e61638e1e0d18d6926fe51d040  kubectl-iacstack-SHA256SUMS' | sha256sum -c -
grep -F "$zip" kubectl-iacstack-SHA256SUMS | sha256sum -c -
unzip -p "$zip" kubectl-iacstack > kubectl-iacstack
echo 'b1fefa62b876451db951fb86e6a243cc694c6d33aa192bed608f1ba051bb0b7d  kubectl-iacstack' | sha256sum -c -
chmod 500 kubectl-iacstack
