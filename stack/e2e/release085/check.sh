#!/bin/bash
# Local fixture only. Verify the fixed target and return a synthetic no-change observation.
set -euo pipefail
test ! -e /var/run/secrets/kubernetes.io/serviceaccount/token
printf '%s' "$IACSTACK_CHECK" | base64 -d | jq -ec --arg w "$IACSTACK_WORKFLOW_UID" '
 select(.version=="v1" and .spec.operation=="Check" and .spec.stackRef.name=="public-test"
 and .spec.alias=="lab-public" and .resolvedSource.reference=="probe-v1" and .resolvedSource.binding=="lab-only") |
 {requestUID,eventID,workflowUID:$w,outcome:"NoChanges"}' > "$CHECK_RESULT"
