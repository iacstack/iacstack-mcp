# Manual Stack-only EKS sandbox — not qualified

No EKS execution or credentials configured by this change. Gate MCP requires no Kubernetes. [Manual workflow](../.github/workflows/stack-eks.yml) has up/test/down actions on exact reviewed main SHA. Use one unique session in a preapproved sandbox, private EKS endpoint and existing private VPC/subnets accessible by a restricted ephemeral self-hosted runner. Proposed template: Kubernetes 1.35, one m6i.large managed node and 20GiB volume; verify availability and budget before approval.

## Prerequisites

Create environment stack-mcp-eks-sandbox with required human reviewer and main-only rule. Dedicated runner labels self-hosted, linux, x64, mcp-eks-sandbox; AWS CLI, kubectl, jq, Python, private endpoint route and pinned setup. Configure environment variables MCP_EKS_ENABLED=true (disabled by default), MCP_EKS_AUTHORIZED_SESSION (unique e.g. test-123), MCP_EKS_ACCOUNT and MCP_EKS_REGION, MCP_EKS_ROLE_ARN (reviewed short-lived OIDC provisioning role restricted to sandbox), MCP_EKS_PRIVATE_SUBNETS_JSON (existing authorized AZ→{id: subnet-...} map). Never configure these in source or provide production identity. Agree cost/time, maximum eight-hour expiry, explicit down responsibility; expiry tags do not automatically delete resources.

## up

Dispatch up, session, full reviewed SHA, UTC expiry. The workflow verifies actual account, names and tags and uses versioned eksctl config. Record ownership and keep same cluster for retest; after partial setup use down for same session, never recreate with a different identity to hide remnants.

## test — prepare, review, observe

1. Dispatch action=test with prepare_fixture=true on the same session/reviewed SHA. The [fixture generator](../stack/e2e/eks_fixture.py) and [installer](../stack/e2e/eks-fixture.sh) create a new tagged namespace, Argo chart 2.0.20 (archive SHA verified), Controller chart v0.5.0 (OCI digest verified), pinned controller image and runner digest, RBAC and an isolated OnDemand stack named local-probe. It performs an actual read-only in-pod check and emits the released execution binding/result; no network provider/state, no real infrastructure apply, no business approval. It requires no helper image or registry write. It stops at FIXTURE_READY; that is setup, not qualification. Do not repeat setup on an existing namespace. A partial setup must be inspected and resolved explicitly; down can remove the dedicated cluster.

2. On the separate independent reviewer terminal create an Ed25519 key using the instructions in [local guide](local.md#optional-operations), sending only base64 DER public key to the authorized operator. On the operator's trusted terminal with private EKS reachability and authorized admin CLI, run (substitute previously approved values; do not expose credentials):

```sh
umask 077
mkdir -m 700 "$HOME/mcp-eks-review"
export PROFILE_DIR="$HOME/mcp-eks-review"
export SESSION=test-123 AUTHORIZED_SESSION=test-123
export SANDBOX_ACCOUNT=REPLACE SANDBOX_REGION=REPLACE
export REVIEWER_PUBLIC_KEY=REPLACE_WITH_PUBLIC_DER_BASE64
bash stack/e2e/eks-review-profile.sh
(cd stack && mkdir -p bin && go build -mod=readonly -trimpath -o bin/ ./cmd/... && go build -mod=readonly -trimpath -o bin/stack-console ./examples/client)
stack/bin/stack-console -server "$PWD/stack/bin/iacstack-mcp" -config "$PROFILE_DIR/operator.json" -kubeconfig "$PROFILE_DIR/operator.kube"
```

The bootstrap checks the session ARN/tags/private endpoint, namespace, exact stack contract and authenticated SA UID/RBAC. AWS CLI exec-auth kubeconfig is used only for administrative setup and never given to MCP. Refresh short-lived static tokens if necessary without deleting the private persistent ledger. Keep credentials, keys and signing ticket out of logs.

3. In the console inspect the exact stack and existing fixed event first. If an mcp-probe event exists, do not create a replacement; observe the retained UID. If no prior attempt exists and the operator authorizes this exact no-op:

```jsonl
{"name":"capabilities","arguments":{}}
{"name":"get_stack_status","arguments":{"name":"local-probe"}}
{"name":"get_request","arguments":{"name":"mcp-probe"}}
{"name":"prepare_operation","arguments":{"kind":"run","stack":"local-probe","requestName":"mcp-probe","overrides":{"operation":"verify"}}}
```

Pass only the ticket to the independent reviewer, who executes iacstack-confirm with the separate private key and personally checks the scope and fresh challenge. Return only nonce/signature within expiry; never simulate human consent. Call request_run in the same session, then get_operation_result with returned UID and a bounded deadline. If delivery uncertain, inspect the same mcp-probe event using get_request; never allocate another ID. Privately preserve actual identity, SSAR and audit/UID evidence. No direct apply. Copy only name and UID for the next test.

4. Dispatch test with prepare_fixture=false, fixture_stack=local-probe, receipt_name=mcp-probe, receipt_uid exact from that request. Workflow uses reader SA with named get only, checks actual static token principal UID and private TLS, denies create/list, reads the stack and UID-bound terminal Succeeded receipt. It does not certify original human consent on its own; that audit remains a separate prerequisite. Before declaring EKS operations qualified, additionally exercise dedicated token expiry/revocation and permission removal between preparation and submission. Missing fixture/receipt or nonterminal result is blocked/failed, not passed. Retain original result for any same-session retest. No signer, admin credential or ticket in pipeline/artifacts.

## down

Dispatch down even on partial provisioning or expired session. Exact cluster and CFN ownership, name and ARN verified before deletion; preserve shared VPC/subnets. Confirm cluster and expected stacks absent. Operator also inspects scoped residual nodegroups, instances, volumes, load balancers, ENIs and security groups; if unverifiable, block rather than broad delete. Record cleanup separately. Run again only within approved budget. No full controller suite or Gate MCP EKS tests.
