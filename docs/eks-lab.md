# Manual Stack-only EKS sandbox — not qualified

No EKS execution or credentials configured by this change. Gate MCP requires no Kubernetes. [Manual workflow](../.github/workflows/stack-eks.yml) has up/test/down actions on exact reviewed main SHA. Use one unique session in a preapproved sandbox, private EKS endpoint and existing private VPC/subnets accessible by a restricted ephemeral self-hosted runner. Proposed template: Kubernetes 1.35, one m6i.large managed node and 20GiB volume; verify availability and budget before approval.

## Prerequisites

Create environment stack-mcp-eks-sandbox with required human reviewer and main-only rule. Dedicated runner labels self-hosted, linux, x64, mcp-eks-sandbox; AWS CLI, kubectl, jq, Python, private endpoint route and pinned setup. Configure environment variables MCP_EKS_ENABLED=true (disabled by default), MCP_EKS_AUTHORIZED_SESSION (unique e.g. test-123), MCP_EKS_ACCOUNT and MCP_EKS_REGION, MCP_EKS_ROLE_ARN (reviewed short-lived OIDC provisioning role restricted to sandbox), MCP_EKS_PRIVATE_SUBNETS_JSON (existing authorized AZ→{id: subnet-...} map). Never configure these in source or provide production identity. Agree cost/time, maximum eight-hour expiry, explicit down responsibility; expiry tags do not automatically delete resources.

## up

Dispatch up, session, full reviewed SHA, UTC expiry. The workflow verifies actual account, names and tags and uses versioned eksctl config. Record ownership and keep same cluster for retest; after partial setup use down for same session, never recreate with a different identity to hide remnants.

## test

Dispatch test with same session and reviewed SHA, fixture_stack, receipt_name and receipt_uid. A missing fixture is blocked. First operator installs pinned, published Controller v0.5.0 chart/runner/CLI and Argo per [qualification](qualification.md), verifies exact digests, prepares harmless OnDemand fixture in namespace mcp-SESSION with label iacstack.io/mcp-session=SESSION. Kind-only helper image cannot be loaded on EKS; a trusted registry and fixture runner require separate operator authorization. No actual cloud workload is necessary.

Prepare SA mcp-reader with named get rights on fixture stack and retained RunRequest and identity-review access; no list/writes. A short-lived TokenRequest supplies static kubeconfig embedded token + verified CA for MCP; AWS CLI exec-auth kubeconfig is rejected and used only for administrative setup. The test verifies actual static SA principal UID, private TLS, named read, deny create/list, read-only capabilities, request UID and stack UID and confirmed Succeeded. It never submits a mutation on the model's behalf.

Separately provision operator SA+UID in dedicated namespace, narrow grants, protected static profile/ledger and independent reviewer per [Stack security](security.md) and [local guide](local.md). Submit one independently signed harmless OnDemand request; record exact principal, SSR/SSAR, audit and terminal receipt privately. Provide only receipt name and UID to pipeline. A known receipt alone does not certify independent consent. Before declaring EKS operations qualified, exercise short-lived token expiry/revocation and permissions removed between preparation/submission in dedicated test identity. No admin credential, signer or ticket in the pipeline/artifact. A failed case is not passed by receipt creation or native Workflow phase.

## down

Dispatch down even on partial provisioning or expired session. Exact cluster and CFN ownership, name and ARN verified before deletion; preserve shared VPC/subnets. Confirm cluster and expected stacks absent. Operator also inspects scoped residual nodegroups, instances, volumes, load balancers, ENIs and security groups; if unverifiable, block rather than broad delete. Record cleanup separately. Run again only within approved budget. No full controller suite or Gate MCP EKS tests.
