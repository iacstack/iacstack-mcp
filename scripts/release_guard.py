"""Checks exact-main evidence, immutable candidate identity and draft assets without external effects."""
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

def candidate_evidence(run, artifact, sha, run_id, artifact_id):
    require(re.fullmatch(r"[a-f0-9]{40}", sha), "invalid SHA")
    require(run_id.isascii() and run_id.isdigit() and artifact_id.isascii() and artifact_id.isdigit(),
            "invalid run or artifact identifier")
    repo = run.get("repository") or {}
    attempt = run.get("run_attempt")
    require(repo.get("full_name") == "iacstack/iacstack-mcp"
            and (run.get("head_repository") or {}).get("id") == repo.get("id")
            and type(repo.get("id")) is int
            and run.get("id") == int(run_id) and run.get("head_sha") == sha
            and run.get("head_branch") == "main"
            and run.get("event") in ("push", "workflow_dispatch")
            and run.get("status") == "completed" and run.get("conclusion") == "success"
            and run.get("path") == ".github/workflows/release.yml"
            and type(attempt) is int and attempt > 0, "wrong or unsuccessful package run")
    source = artifact.get("workflow_run") or {}
    require(artifact.get("id") == int(artifact_id)
            and artifact.get("expired") is False
            and artifact.get("name") == f"mcp-linux-amd64-{sha}-{attempt}"
            and re.fullmatch(r"sha256:[a-f0-9]{64}", artifact.get("digest") or "")
            and source.get("id") == int(run_id)
            and source.get("repository_id") == repo["id"]
            and source.get("head_repository_id") == repo["id"]
            and source.get("head_branch") == "main" and source.get("head_sha") == sha,
            "wrong, expired or unbound candidate artifact")

def expected_archives(version, stack_only=False):
    require(re.fullmatch(r"(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)", version), "invalid VERSION")
    if stack_only:
        require(version == "0.2.0", "unreviewed Stack version")
        return {f"iacstack-mcp_v{version}_linux_amd64.tar.gz"}
    return {f"{name}_v{version}_linux_amd64.tar.gz" for name in ("iacstack-mcp", "iac-policy-gate-mcp")}

def draft_assets(drafts, sha, version, notes, stack_only=False):
    expected = expected_archives(version, stack_only) | {"SHA256SUMS"}
    title = "IaC Stack MCP" if stack_only else "IaC Stack MCP and IaC Policy Gate MCP"
    require(isinstance(drafts, list) and len(drafts) == 1, "missing or ambiguous release draft")
    draft = drafts[0]
    require(draft.get("draft") is True and draft.get("prerelease") is False
            and draft.get("target_commitish") == sha and draft.get("tag_name") == f"v{version}"
            and draft.get("name") == f"{title} v{version}"
            and (draft.get("body") or "").rstrip() == notes.rstrip(), "draft identity mismatch")
    names = []
    for asset in draft.get("assets", []):
        name = asset.get("name")
        require(name in expected and name not in names and asset.get("state") == "uploaded"
                and type(asset.get("id")) is int, "unexpected, duplicate or incomplete draft asset")
        names.append(name)
    return names

def archives(directory, version, stack_only=False):
    expected = expected_archives(version, stack_only)
    files = list(directory.iterdir())
    require({p.name for p in files} == expected | {"SHA256SUMS"}
            and all(p.is_file() and not p.is_symlink() for p in files), "unexpected or unsafe archive files")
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
    elif mode == "candidate":
        sha, run_id, artifact_id, run_file, artifact_file = args
        candidate_evidence(json.loads(Path(run_file).read_text()), json.loads(Path(artifact_file).read_text()), sha, run_id, artifact_id)
    elif mode in ("draft", "stack-draft"):
        sha, version, notes_file = args
        for name in draft_assets(json.load(sys.stdin), sha, version, Path(notes_file).read_text(), mode == "stack-draft"):
            print(name)
    elif mode in ("archives", "stack-archives"):
        archives(Path(args[0]), args[1], mode == "stack-archives")
    else:
        raise ValueError("invalid guard")
if __name__ == "__main__":
    main()
