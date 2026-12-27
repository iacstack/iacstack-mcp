"""Render release examples through the installed console. Never register or approve from here."""
import hashlib
import json
from pathlib import Path
import subprocess
import sys

if not __debug__:
    sys.exit("Assertions required")
app, cli, lab = [Path(x).resolve(strict=True) for x in sys.argv[1:]]
for engine, tool in (("argo", "terraform"), ("tekton", "opentofu")):
    ref = (lab / (tool + ".ref")).read_text().strip()
    target = "review-" + engine
    q = dict(name=target, tool=tool, engine=engine, preset="manual-approval")
    cmd = [app / "bin/stack-console", "-server", app / "bin/iacstack-mcp", "-offline",
           "-cli", cli, "-" + tool + "-runner", ref]
    result = subprocess.run(cmd, text=True, timeout=40, check=True, capture_output=True,
                            input=json.dumps(dict(name="generate_workflow", arguments=q)) + "\n")
    data = json.loads(result.stdout)["data"]
    assert data["passed"] and data["generationExit"] == 0 and ref in data["workflowYAML"]
    assert data["test"]["effect"] == "none" and data["test"]["engine"] == engine
    subprocess.run([cli, "generate", "workflow", "--engine", engine, "--name", target, "--tool", tool,
                    "--preset", q["preset"], "--backend", "pvc", "--runner-image", ref,
                    "--output", target], check=True, cwd=lab, stdout=subprocess.DEVNULL)
    for file, field in [("workflow.yaml", "workflowYAML"), ("examples/stack.example.yaml", "exampleYAML"),
                        ("generation.lock.yaml", "lockYAML")]:
        raw = data[field].encode()
        assert raw == (lab / target / file).read_bytes()
        # The lab registers exactly the console output.
        with (lab / (target + "-" + field + ".yaml")).open("xb") as f:
            f.write(raw)
        print("PASS", target, field, hashlib.sha256(raw).hexdigest())
    # Use a unique name already scoped by the lab RBAC. Compare the entire spec
    # to the unmodified public CLI example before creating this new intent.
    import yaml
    spec = yaml.safe_load(data["exampleYAML"])["spec"]
    source = spec["sourceRef"]
    intent = dict(name=target, workflow=target, inputs=spec["inputs"], **source)
    result = subprocess.run(cmd, text=True, timeout=30, check=True, capture_output=True,
                            input=json.dumps(dict(name="draft_stack", arguments=intent)) + "\n")
    manifest = json.loads(result.stdout)["data"]["manifest"]
    assert manifest["spec"] == spec and manifest["metadata"] == {"name": target}
    with (lab / (target + "-intent.json")).open("x") as f:
        json.dump(manifest, f)
    print("PASS", target, "draft_stack spec identical")
