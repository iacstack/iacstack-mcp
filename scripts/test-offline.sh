#!/usr/bin/env bash
# Static and fixture checks. No cluster, credentials, AWS or downloads.
set -euo pipefail
cd "$(dirname "$0")/.."
bash scripts/version.sh check
for p in scripts/*.sh stack/e2e/*.sh stack/e2e/release085/*.sh stack/e2e/recipe/*.sh policy-gate/e2e/*.sh; do bash -n "$p"; done
python3 -B -m unittest discover -s stack/e2e -p 'test_eks_session.py'
python3 -B -m unittest discover -s scripts -p 'test_release_guard.py'
bash stack/e2e/test-cleanup.sh
