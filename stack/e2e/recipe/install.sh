#!/usr/bin/env bash
# Source after fetching the verified inputs described in docs/runner-020.md.
set -euo pipefail
[[ "$CONTEXT" == "kind-$id" && "$id" =~ ^iacstack-mcp-v1-020-[a-z0-9]{8}$ && "$(kubectl --kubeconfig "$LAB/kube" config current-context)" == "$CONTEXT" ]]
kc() { kubectl --context "$CONTEXT" --kubeconfig "$LAB/kube" "$@"; }
echo "5cb3fcefd66bc041e5a9141ffc75e65651a17776dc3d40744c15167eed3e211d  $LAB/services.yaml" | sha256sum --strict -c -
hc() { helm --kube-context "$CONTEXT" --kubeconfig "$LAB/kube" "$@"; }
for tool in terraform opentofu;do
  image="$id-$tool:recipe"
  [[ "$(docker image inspect --format '{{.Id}}' "$image")" == "$(cat "$LAB/image-$tool")" ]]
  kind load docker-image --name "$id" "$image"
  node="$id-control-plane"
  digest=$(docker exec "$node" ctr -n k8s.io images ls | awk -v tag="docker.io/library/$image" '$1==tag{print $3}')
  [[ "$digest" =~ ^sha256:[a-f0-9]{64}$ ]]
  ref="docker.io/library/$id-$tool@$digest"
  docker exec "$node" ctr -n k8s.io images tag "docker.io/library/$image" "$ref" || docker exec "$node" crictl inspecti "$ref" >/dev/null
  printf '%s' "$ref" > "$LAB/$tool.ref"
done
kc create namespace argo-workflows
kc create namespace tekton-lab
kc create namespace platform-system
# A single synthetic bucket for sanitized Argo previews, on the local Moto server only.
sed -n '1,/^      *tcpSocket: {port: 9000}/p' "$LAB/services.yaml" | sed "s|iacstack-artifacts:local|$id-store:lab|" | kc create -f -
kc -n argo-workflows rollout status deployment/artifact-store --timeout=120s
kc -n argo-workflows exec deployment/artifact-store -- python -c 'from urllib.request import Request,urlopen; assert urlopen(Request("http://127.0.0.1:9000/iacstack-artifacts",method="PUT"),timeout=5).status==200'
openssl req -x509 -nodes -newkey rsa:2048 -keyout "$LAB/reviewer.key" -out "$LAB/reviewer.crt" -subj /CN=localhost -addext subjectAltName=IP:127.0.0.1,DNS:localhost -days 1 2>/dev/null
kc -n argo-workflows create secret tls argo-server-tls --key="$LAB/reviewer.key" --cert="$LAB/reviewer.crt"
hc install argo-workflows "$LAB/argo-workflows-2.0.20.tgz" -n argo-workflows -f e2e/recipe/argo.yaml --wait --timeout=5m >"$LAB/argo-install.log"
for ns in argo-workflows tekton-lab; do
  kc -n "$ns" create sa iacstack-runner
  kc -n "$ns" create sa viewer
  kc -n "$ns" create sa reviewer
done
kc -n argo-workflows create role results --verb=create,patch --resource=workflowtaskresults.argoproj.io
kc -n argo-workflows create rolebinding results --role=results --serviceaccount=argo-workflows:iacstack-runner
kc -n tekton-lab create role publish-review --verb=create --resource=secrets
kc -n tekton-lab create rolebinding publish-review --role=publish-review --serviceaccount=tekton-lab:iacstack-runner
kc -n argo-workflows create role artifact-access --verb=get --resource=secrets --resource-name=e2e-artifact-keys
kc -n argo-workflows create rolebinding artifact-access --role=artifact-access --serviceaccount=argo-workflows:reviewer
hc install iacstack-controller "$LAB/iacstack-controller-0.8.5.tgz" -n platform-system -f e2e/recipe/controller.yaml --wait --timeout 4m > "$LAB/manager-install.log"
for engine in argo tekton; do
  ns=argo-workflows; stacks=platform-system
  if [[ "$engine" == tekton ]];then ns=tekton-lab;stacks=tekton-lab;fi
  kc -n "$stacks" create role runner --verb=get --resource=iacstacks.iacstack.io --resource-name="review-$engine"
  kc -n "$stacks" create role claims --verb=create --resource=iacstackclaims.iacstack.io
  for role in runner claims; do
    kc -n "$stacks" create rolebinding "$role" --role="$role" --serviceaccount="$ns:iacstack-runner"
  done
  kc -n "$stacks" create role observe --verb=get --resource=iacstacks.iacstack.io,iacstackrunrequests.iacstack.io,iacstackreconcilerequests.iacstack.io
  kc -n "$stacks" create rolebinding observe --role=observe --serviceaccount="$ns:viewer"
  kc -n "$ns" create role evidence --verb=get --resource=workflows.argoproj.io,workflowtemplates.argoproj.io,pipelines.tekton.dev,pipelineruns.tekton.dev,taskruns.tekton.dev,customruns.tekton.dev
  kc -n "$ns" create rolebinding evidence --role=evidence --serviceaccount="$ns:viewer" --serviceaccount="$ns:reviewer"
  for vol in work state; do
    kc -n "$ns" create -f - <<EOF
apiVersion: v1
kind: PersistentVolumeClaim
metadata: {name: review-$engine-$vol}
spec:
  storageClassName: standard
  accessModes: [ReadWriteOnce]
  resources: {requests: {storage: 128Mi}}
EOF
  done
done
