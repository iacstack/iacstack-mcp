"""Run official SDK console → stdio → official Linux amd64 plugin on public examples."""
import hashlib
import json
from pathlib import Path
import subprocess
import sys
import tempfile

if not __debug__:
    sys.exit("Run without -O")
server, console, cli = [Path(x).resolve(strict=True) for x in sys.argv[1:4]]
assert hashlib.sha256(cli.read_bytes()).hexdigest() == "b1fefa62b876451db951fb86e6a243cc694c6d33aa192bed608f1ba051bb0b7d"
assert subprocess.check_output([cli, "version"], text=True).strip() == "kubectl-iacstack v0.8.5"
base = [console, "-server", server, "-offline"]
canary = "SYNTHETIC_DO_NOT_ECHO_531"


def call(*rows, plugin=True, file=None, pins=()):
    cmd = base + (["-cli", cli] if plugin else []) + (["-workflow", file] if file else [])
    cmd.extend(pins)
    wire = "".join(json.dumps(dict(name=k, arguments=q)) + "\n" for k, q in rows)
    p = subprocess.run(cmd, input=wire, capture_output=True, text=True, timeout=50, check=True,
                       env={"HOME": "/nonexistent", "KUBECONFIG": "/nonexistent", "LAB_SENTINEL": canary})
    assert canary not in p.stdout + p.stderr
    assert all(n not in p.stderr for n in ["request_run", "prepare_operation", "get_stack_status"])
    out = [json.loads(line) for line in p.stdout.splitlines()]
    assert len(out) == len(rows)
    for r in out:
        if isinstance(r, dict):
            assert r["schema"] == "stack/adoption/v1" and not r["cluster"] and not r["namespace"]
    return [r["data"] if isinstance(r, dict) else r[0]["text"] for r in out]


def admit(name, doc):
    if len(sys.argv) == 4:
        return
    kube, context = sys.argv[4:]
    assert context.startswith("kind-iacstack-mcp-v1-")
    ns = "tekton-lab" if name == "tekton" else "argo-workflows" if name == "argo" else "platform-system"
    subprocess.run(["kubectl", "--context", context, "--kubeconfig", kube, "-n", ns, "create",
                    "--validate=strict", "--dry-run=server", "-f", "-"], text=True, input=doc, check=True,
                   timeout=30, stdout=subprocess.DEVNULL)
    print("PASS admission", name)


intent = dict(name="compute", repository="catalog", path="examples/app", version="v1",
              workflow="lab-public", dependsOn=[dict(name="network", checkOnOutputChange=True)],
              inputRefs=dict(network_id=dict(stack="network", output="network_id")),
              inputs=dict(enabled=False, size=0, label="007", opts={"tests": [2, True]}),
              outputs=["tier"], executionData=["LAB_TOOL"])
caps, pt, en, draft, bad, old, missing, report, cancel = call(
    ("capabilities", {}), ("get_guides", {"language": "pt-BR"}), ("get_guides", {}),
    ("draft_stack", intent), ("draft_stack", dict(intent, dependsOn=[])),
    ("get_guides", {"controller": "v0.5.0"}),
    ("generate_workflow", dict(engine="argo", name="demo", tool="opentofu")),
    ("draft_feedback", dict(action="draft", scenario="contract", category="configuration")),
    ("draft_feedback", dict(action="cancel")), plugin=False)
assert not caps["operationsConfigured"] and not caps["generate"]
assert len(pt["guides"]) == len(en["guides"]) == 10
assert draft["manifest"]["spec"]["inputs"] == intent["inputs"]
assert bad == "InvalidInput" and old == missing == "Unsupported"
assert not report["sent"] and report["reviewRequired"] and cancel == {"cancelled": True, "sent": False}
diff, symptom = call(("compare_drafts", {"before": intent, "after": dict(intent,mode="Continuous")}),
                     ("draft_feedback", dict(action="draft", scenario="contract", observed="InvalidProfile")), plugin=False)
assert list(diff["fields"]) == ["reconciliation"] and diff["beforeSHA256"] == draft["sha256"]
assert symptom["hypothesis"] == "configuration" and "InvalidProfile" in symptom["markdown"]
print("PASS cluster-free discovery, EN/PT, typed draft, invalid edge, unsupported version, absent CLI, local feedback and cancellation")
admit("stack", json.dumps(draft["manifest"]))
with tempfile.TemporaryDirectory() as tmp:
    file = Path(tmp) / "workflow.yaml"
    file.write_text("kind: " + canary + "\n")
    invalid, = call(("validate_workflow", {}), file=file)
    assert not invalid["passed"] and invalid["validate"]["code"] == 2 and "test" not in invalid
    link = Path(tmp) / "link.yaml"
    link.symlink_to(file)
    for args in (["-cli", file], ["-cli", cli, "-workflow", link], ["-kubeconfig", file]):
        p = subprocess.run([server, "-offline", *args], input=b"", capture_output=True, timeout=10)
        assert p.returncode and canary.encode() not in p.stdout + p.stderr
    print("PASS invalid document, pin, symlink, mode isolation and redaction")
    # Placeholder digests for offline CLI parity and dry-run only. Never submitted for execution.
    test_image = "registry.invalid/test/recipe@sha256:" + "3" * 64
    q = dict(name="demo", engine="argo", tool="terraform")
    assert call(("generate_workflow", q)) == ["Unsupported"]
    assert call(("generate_workflow", dict(q,preset="policy-gate")), pins=["-terraform-runner", test_image]) == ["Unsupported"]
    assert call(("generate_workflow", q), pins=["-opentofu-runner", test_image]) == ["Unsupported"]
    for engine in ("argo", "tekton"):
        for tool, preset in [("terraform", "manual-approval"), ("opentofu", "policy-gate"), ("opentofu", "direct-apply")]:
            name = "test-" + engine + "-" + preset
            q = dict(name=name, engine=engine, tool=tool, preset=preset)
            out, = call(("generate_workflow", q), pins=["-" + tool + "-runner",test_image,"-runner-gate-v121"])
            assert out["passed"] and out["generationExit"] == 0
            assert test_image in out["workflowYAML"] and "localhost/iacstack-workflow" not in out["workflowYAML"]
            file.write_text(out["workflowYAML"])
            target = Path(tmp) / name
            subprocess.run([cli, "generate", "workflow", "--name", name, "--engine", engine, "--tool", tool,
                            "--preset", preset, "--backend", "pvc", "--runner-image",test_image,"--output", name], check=True,
                           cwd=tmp, stdout=subprocess.DEVNULL, timeout=15)
            assert file.read_bytes() == (target / "workflow.yaml").read_bytes()
            assert out["exampleYAML"] == (target / "examples/stack.example.yaml").read_text()
            assert out["lockYAML"] == (target / "generation.lock.yaml").read_text()
            prior = file.read_bytes()
            checked, = call(("validate_workflow", {}), file=file)
            assert checked["passed"] and checked["sha256"] == out["sha256"] and file.read_bytes() == prior
            for verb in ("validate", "test"):
                data = json.loads(subprocess.check_output([cli, "contract", verb, file, "--output", "json"], timeout=15))
                assert all(data[k] == v for k, v in checked[verb].items()) and checked[verb] == out[verb]
            print("PASS", name, tool, out["test"]["proof"])
            admit(engine, out["workflowYAML"])
            admit("stack", out["exampleYAML"])
