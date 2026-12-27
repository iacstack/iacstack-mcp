"""Verify an explicitly selected Stack archive built from this checkout."""
import hashlib
import json
from pathlib import Path
import subprocess
import sys
import tarfile
import tempfile

if not __debug__:
    sys.exit("Assertions required")
repo = Path(__file__).resolve().parents[1]
dist = Path(sys.argv[1]).resolve()
release = len(sys.argv) == 4 and sys.argv[3] == "--release-stack"
assert release or len(sys.argv) in [2, 3]
version = subprocess.check_output(["bash", "scripts/version.sh", "print", "stack"],
                                  cwd=repo, text=True).strip()
base = f"iacstack-mcp_v{version}_linux_amd64"
archive = dist / (base + ".tar.gz")
assert set(dist.iterdir()) == {archive, dist / "SHA256SUMS"}
with archive.open("rb") as stream:
    digest = hashlib.file_digest(stream, "sha256").hexdigest()
assert (dist / "SHA256SUMS").read_text() == f"{digest}  {archive.name}\n"


def git(ref):
    return subprocess.check_output(["git", "rev-parse", ref], cwd=repo, text=True).strip()


with tempfile.TemporaryDirectory() as work:
    root = Path(work)
    with tarfile.open(archive) as package:
        package.extractall(root, filter="data")
    app = root / base
    assert list(root.iterdir()) == [app] and not (app / "policy-gate").exists()
    assert (app / "stack/VERSION").read_text().strip() == version
    assert (app / "BUILD").read_text().splitlines() == [
        "server=iacstack-mcp", f"version=v{version}", "commit=" + git("HEAD"),
        "platform=linux/amd64", "component=stack", "tree=" + git("HEAD^{tree}"),
        "channel=stack-release" if release else "channel=local-development",
    ]
    for name in ["LICENSE", "THIRD_PARTY_NOTICES.txt", "RELEASE.md" if release else "DEVELOPMENT.txt"]:
        assert (app / name).stat().st_size > 0
    if release:
        assert not (app / "DEVELOPMENT.txt").exists()
        assert (app / "RELEASE.md").read_bytes() == (repo / "stack/RELEASE.md").read_bytes()
        assert (app / "stack/Runner.Dockerfile").read_bytes() == (repo / "stack/e2e/recipe/Dockerfile").read_bytes()
        assert (app / "stack/plugin085.sh").read_bytes() == (repo / "stack/e2e/plugin085.sh").read_bytes()
    binaries = app / "bin"
    expected = {"iacstack-mcp", "stack-console", "iacstack-confirm"}
    assert {f.name for f in binaries.iterdir()} == expected
    assert {line.split()[1] for line in (app / "BINARIES.sha256").read_text().splitlines()} == {
        "bin/" + name for name in expected
    }
    subprocess.run(["sha256sum", "--strict", "-c", "BINARIES.sha256"], cwd=app, check=True)

    # The same offline-only discovery fixture as the joint console smoke.
    config, kube = root / "stack.json", root / "offline.kube"
    config.write_text(json.dumps(dict(cluster="lab", context="lab", namespace="graph")))
    kube.write_text(json.dumps({
        "apiVersion": "v1", "kind": "Config",
        "clusters": [{"name": "offline", "cluster": {"server": "https://127.0.0.1:1"}}],
        "users": [{"name": "reader", "user": {"token": "offline-smoke-only"}}],
        "contexts": [{"name": "lab", "context": {"cluster": "offline", "user": "reader"}}],
    }))
    result = subprocess.run([binaries / "stack-console", "-server", binaries / "iacstack-mcp",
                             "-config", config, "-kubeconfig", kube], env={"LANG": "C"},
                            input='{"name":"capabilities","arguments":{}}\n', text=True,
                            capture_output=True, timeout=30, check=True)
    reply = json.loads(result.stdout)
    assert reply["schema"] == "stack/v1"
    cap = reply["data"]
    assert cap["version"] == version and cap["operationsConfigured"] is False
    assert cap["discovery"]["status"] == "Unavailable"
    assert cap["manualRetry"] == "Unsupported"
    if len(sys.argv) >= 3:
        subprocess.run([sys.executable, "-B", repo / "stack/e2e/offline085.py",
                        binaries / "iacstack-mcp", binaries / "stack-console", sys.argv[2]], check=True)
    print(f"Stack {version} archive {digest}: identity, notices, binaries and stdio OK")
