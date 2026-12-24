"""Checks exact-main push evidence and archive identity without external effects."""
import hashlib
import json
from pathlib import Path
import re
import sys

def require(ok, why):
    if not ok:
        raise ValueError(why)

def push_evidence(doc, sha, path):
    require(re.fullmatch(r"[a-f0-9]{40}", sha), "invalid SHA")
    runs = doc.get("workflow_runs", [])
    require(bool(runs), "missing main push evidence")
    run = runs[0]
    require(run.get("head_sha") == sha and run.get("head_branch") == "main"
            and run.get("event") == "push" and run.get("conclusion") == "success"
            and run.get("path") == path, "missing/failed/stale/non-push evidence")

def qualification_evidence(run, sha):
    require(run.get("head_sha") == sha and run.get("head_branch") == "main"
            and run.get("event") == "workflow_dispatch" and run.get("conclusion") == "success"
            and run.get("path") == ".github/workflows/stack-kind.yml"
            and run.get("display_title") == "Stack Kind released " + sha,
            "wrong qualification run or lane")

def archives(directory, version):
    require(re.fullmatch(r"(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)", version), "invalid VERSION")
    expected = {f"{name}_v{version}_linux_amd64.tar.gz" for name in ("iacstack-mcp", "iac-policy-gate-mcp")}
    entries = {}
    for line in (directory / "SHA256SUMS").read_text().splitlines():
        match = re.fullmatch(r"([a-f0-9]{64})  ([a-z0-9_.-]+)", line)
        require(match is not None, "invalid checksum line")
        digest, name = match.groups()
        require(name not in entries, "duplicate checksum")
        entries[name] = digest
    require(set(entries) == expected, "archive names mismatch")
    for name, digest in entries.items():
        path = directory / name
        require(path.is_file() and not path.is_symlink(), "archive missing or unsafe")
        with path.open("rb") as file:
            require(hashlib.file_digest(file, "sha256").hexdigest() == digest, "archive digest mismatch")

def main():
    mode, *args = sys.argv[1:]
    if mode == "push":
        push_evidence(json.load(sys.stdin), *args)
    elif mode == "qualification":
        qualification_evidence(json.load(sys.stdin), *args)
    elif mode == "archives":
        archives(Path(args[0]), args[1])
    else:
        raise ValueError("invalid guard")
if __name__ == "__main__":
    main()
