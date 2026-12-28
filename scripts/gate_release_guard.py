"""Gate-only exact candidate controls, separate from historical Stack/joint release guards."""
import hashlib
import json
from pathlib import Path
import re
import sys

from release_guard import require

VERSION = "0.2.0"
TAG = "gate-v" + VERSION
ASSET = f"iac-policy-gate-mcp_v{VERSION}_linux_amd64.tar.gz"
TITLE = f"IaC Policy Gate MCP v{VERSION}"
WORKFLOW = ".github/workflows/gate-release.yml"
DIGEST = re.compile(r"[a-f0-9]{64}")
COMMIT = re.compile(r"[a-f0-9]{40}")

def strict_object(pairs):
    out = {}
    for key, value in pairs:
        require(key not in out, "duplicate JSON key")
        out[key] = value
    return out

def manifest(path):
    doc = json.loads(Path(path).read_text(), object_pairs_hook=strict_object)
    require(set(doc) == {"schema", "tag", "commit", "checksumsSha256", "archiveSha256", "binarySha256"}
            and type(doc["schema"]) is int and doc["schema"] == 1, "invalid upstream release manifest")
    require(re.fullmatch(r"v[1-9][0-9]*\.[0-9]+\.[0-9]+", doc["tag"])
            and tuple(map(int,doc["tag"][1:].split("."))) > (1,2,1) and COMMIT.fullmatch(doc["commit"]), "unqualified official source-map release")
    for key in ("checksumsSha256", "archiveSha256", "binarySha256"):
        require(DIGEST.fullmatch(doc[key]), "invalid upstream SHA-256")
    return doc

def upstream(doc, release, commit):
    require(release.get("tag_name") == doc["tag"] and release.get("draft") is False and
            release.get("prerelease") is False and isinstance(release.get("published_at"), str) and
            commit.get("sha") == doc["commit"], "no exact published upstream release")
    names = {"SHA256SUMS": doc["checksumsSha256"],
             f"iac-policy-gate_{doc['tag']}_linux_amd64.tar.gz": doc["archiveSha256"]}
    seen = set()
    for asset in release.get("assets", []):
        name = asset.get("name")
        if name in names:
            require(name not in seen and asset.get("state") == "uploaded" and
                    asset.get("digest") == "sha256:" + names[name], "upstream asset identity mismatch")
            seen.add(name)
    require(seen == set(names), "official upstream assets missing")

def candidate(run, artifact, sha, run_id, artifact_id):
    require(COMMIT.fullmatch(sha) and run_id.isascii() and run_id.isdigit() and
            artifact_id.isascii() and artifact_id.isdigit(), "invalid candidate identity")
    repo = run.get("repository") or {}
    attempt = run.get("run_attempt")
    require(repo.get("full_name") == "iacstack/iacstack-mcp" and type(repo.get("id")) is int
            and (run.get("head_repository") or {}).get("id") == repo["id"]
            and run.get("id") == int(run_id) and run.get("head_sha") == sha
            and run.get("head_branch") == "main" and run.get("event") in ("push", "workflow_dispatch")
            and run.get("status") == "completed" and run.get("conclusion") == "success"
            and run.get("path") == WORKFLOW and type(attempt) is int and attempt > 0, "wrong or unsuccessful Gate package run")
    source = artifact.get("workflow_run") or {}
    require(artifact.get("id") == int(artifact_id) and artifact.get("expired") is False
            and artifact.get("name") == f"gate-mcp-linux-amd64-{sha}-{attempt}"
            and re.fullmatch(r"sha256:[a-f0-9]{64}", artifact.get("digest") or "")
            and source.get("id") == int(run_id) and source.get("repository_id") == repo["id"]
            and source.get("head_repository_id") == repo["id"] and source.get("head_branch") == "main"
            and source.get("head_sha") == sha, "wrong, expired or unbound Gate artifact")

def archives(directory):
    root = Path(directory)
    files = list(root.iterdir())
    require({p.name for p in files} == {ASSET, "SHA256SUMS"} and all(p.is_file() and not p.is_symlink() for p in files),
            "unexpected Gate archive files")
    line = (root / "SHA256SUMS").read_text().splitlines()
    require(len(line) == 1 and re.fullmatch(r"[a-f0-9]{64}  " + re.escape(ASSET), line[0]), "invalid Gate checksums")
    with (root / ASSET).open("rb") as f:
        require(hashlib.file_digest(f, "sha256").hexdigest() == line[0][:64], "Gate archive digest mismatch")

def draft_assets(drafts, sha, notes):
    require(COMMIT.fullmatch(sha) and isinstance(drafts, list) and len(drafts) == 1, "missing or ambiguous Gate draft")
    draft = drafts[0]
    require(draft.get("draft") is True and draft.get("prerelease") is False
            and draft.get("target_commitish") == sha and draft.get("tag_name") == TAG
            and draft.get("name") == TITLE and (draft.get("body") or "").rstrip() == notes.rstrip(),
            "Gate draft identity mismatch")
    names = []
    for asset in draft.get("assets", []):
        name = asset.get("name")
        require(name in {ASSET, "SHA256SUMS"} and name not in names and asset.get("state") == "uploaded"
                and type(asset.get("id")) is int, "unexpected Gate draft asset")
        names.append(name)
    return names

def main():
    mode, *args = sys.argv[1:]
    if mode == "manifest":
        print(json.dumps(manifest(args[0])))
    elif mode == "upstream":
        upstream(manifest(args[0]), json.loads(Path(args[1]).read_text()), json.loads(Path(args[2]).read_text()))
    elif mode == "candidate":
        sha, run_id, artifact_id, run_file, artifact_file = args
        candidate(json.loads(Path(run_file).read_text()), json.loads(Path(artifact_file).read_text()), sha, run_id, artifact_id)
    elif mode == "archives":
        archives(args[0])
    elif mode == "draft":
        for name in draft_assets(json.load(sys.stdin), args[0], Path(args[1]).read_text()):
            print(name)
    else:
        raise ValueError("invalid Gate guard mode")
if __name__ == "__main__":
    main()
