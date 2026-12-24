"""Use the packaged clients and their own stdio servers in a private directory."""
import hashlib
import json
from pathlib import Path
import subprocess
import sys

if not __debug__:
    sys.exit("Assertions required")
root, cli, source = map(Path, sys.argv[1:4])
version = sys.argv[4]
stack = root / f"iacstack-mcp_v{version}_linux_amd64" / "bin"
gate = root / f"iac-policy-gate-mcp_v{version}_linux_amd64"
config = root / "stack.json"
config.write_text(json.dumps(dict(cluster="lab", context="lab", namespace="graph")))
# No ambient credentials. This synthetic address must fail discovery.
kube = root / "offline.kube"
kube.write_text(json.dumps({
    "apiVersion": "v1", "kind": "Config",
    "clusters": [{"name": "offline", "cluster": {"server": "https://127.0.0.1:1"}}],
    "users": [{"name": "reader", "user": {"token": "offline-smoke-only"}}],
    "contexts": [{"name": "lab", "context": {"cluster": "offline", "user": "reader"}}],
}))
env = {"LANG": "C"}
out = subprocess.run([stack / "stack-console", "-server", stack / "iacstack-mcp",
                      "-config", config, "-kubeconfig", kube],
                     env=env, input='{"name":"capabilities","arguments":{}}\n',
                     capture_output=True, check=True, text=True, timeout=30)
cap = json.loads(out.stdout)["data"]
assert cap["version"] == version and cap["manualRetry"] == "Unsupported"
assert cap["operationsConfigured"] is False and cap["discovery"]["status"] == "Unavailable"
assert "request_run" not in out.stderr and "request_retry" not in out.stderr
refused = subprocess.run([stack / "iacstack-confirm"], env=env, start_new_session=True,
                         capture_output=True, timeout=5)
assert refused.returncode == 1 and not refused.stdout
print("Stack console: offline discovery, read-only defaults and protected reviewer passed")

digest = "sha256:459d3e3cd6030c8a0128a9340ce07e3ff7049c8dea3a9f1bbd92361c1ff7ebe2"
assert "sha256:" + hashlib.sha256(cli.read_bytes()).hexdigest() == digest
profile = json.loads((gate / "policy-gate/examples/profile.json").read_text())
dest = root / "out"
dest.mkdir(mode=0o700)
profile.update(contract="8f089017af714b4181af9b10e01b05e517fa3ba3",
               binary=str(cli), binaryDigest=digest, inputRoot=str(source),
               policyRoot=str(source), exportRoot=str(dest))
config = root / "gate.json"
config.write_text(json.dumps(profile))
with subprocess.Popen([gate / "bin/gate-console", "-server", gate / "bin/iac-policy-gate-mcp",
                       "-config", config], stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                      env=env, text=True) as client:
    def call(name, **args):
        print(json.dumps(dict(name=name, arguments=args)), file=client.stdin, flush=True)
        return json.loads(client.stdout.readline())["data"]

    cap = call("capabilities")
    assert cap["serverVersion"] == version and cap["cliVersion"] == "v1.2.1"
    assert cap["status"] == "Verified" and cap["exportSARIF"]
    assert len(call("list_profiles")["profiles"]) == 3
    for sample, decision in [("passing", "Allow"), ("failing", "Deny")]:
        result = call("evaluate_plan", input=sample, profile="uat")
        assert result["exitCode"] == 0 and result["deploymentDecision"] == decision
    result = call("evaluate_iam", input="identity", profile="iam")
    assert result["exitCode"] == 0 and result["findings"] == 1
    review = result["reviewId"]
    assert call("explain_findings", reviewId=review)["items"][0]["rule"] == "iam.pass-role"
    artifact = call("export_sarif", reviewId=review)
    report = dest / artifact["name"]
    assert report.parent == dest and report.stat().st_mode & 0o777 == 0o600
    assert artifact["digest"] == "sha256:" + hashlib.sha256(report.read_bytes()).hexdigest()
    assert json.loads(report.read_bytes())["version"] == "2.1.0"
    client.stdin.close()
    assert client.wait(timeout=5) == 0
print("Gate console: official CLI, profiles, Allow, Deny, IAM, findings and SARIF passed")
