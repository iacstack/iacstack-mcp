import hashlib
from pathlib import Path
import tempfile
import unittest
import release_guard as m

SHA = "a"*40
WORKFLOWS = ["stack.yml", "policy-gate.yml", "release.yml"]

class ReleaseGuardTests(unittest.TestCase):
    def test_main_push_filters_removed(self):
        root = Path(__file__).resolve().parents[1]
        for file in WORKFLOWS:
            with self.subTest(workflow=file):
                yml = (root/".github"/"workflows"/file).read_text()
                push = yml.split("  push:\n",1)[1].split("\npermissions:",1)[0].split("\n  workflow_dispatch:",1)[0]
                self.assertIn("branches: [main]", push)
                self.assertNotIn("paths:", push)
                self.assertNotIn("paths-ignore:", push)
                run = {"head_sha":SHA,"head_branch":"main","event":"push","conclusion":"success","path":".github/workflows/"+file}
                m.push_evidence({"workflow_runs":[run]}, SHA, run["path"])
    def test_release_uses_only_approved_candidate(self):
        root = Path(__file__).resolve().parents[1]
        yml = (root/".github/workflows/release.yml").read_text()
        package, publish = yml.split("  publish:\n    if:", 1)
        self.assertIn("github.event_name != 'workflow_dispatch' || !inputs.publish", package)
        self.assertIn("steps.unreleased.outputs.stage == 'true'", package)
        self.assertNotIn("needs: package", publish)
        self.assertNotIn("scripts/package.sh", publish)
        self.assertNotIn("scripts/smoke.sh", publish)
        self.assertNotIn("--clobber", publish)
        self.assertIn("candidate_artifact_id", publish)
        self.assertIn("github-token:", publish)
        self.assertIn("scripts/release_guard.py candidate", publish)
        self.assertIn("sha256sum --strict -c -", publish)
        kind = (root/".github/workflows/stack-kind.yml").read_text()
        self.assertIn("scripts/release_guard.py push", kind)
        self.assertIn('if [[ "$LANE" != released ]]; then go test -race', kind)

    def test_candidate_identity(self):
        repo = {"id": 23, "full_name": "iacstack/iacstack-mcp"}
        run = {"repository": repo, "head_repository": repo, "run_attempt": 1, "id": 42,
               "head_sha": SHA, "head_branch": "main", "event": "push", "status": "completed",
               "conclusion": "success", "path": ".github/workflows/release.yml"}
        source = {"id": 42, "repository_id": 23, "head_repository_id": 23,
                  "head_branch": "main", "head_sha": SHA}
        artifact = {"id": 84, "name": f"mcp-linux-amd64-{SHA}-1", "expired": False,
                    "digest": "sha256:" + "c"*64, "workflow_run": source}
        m.candidate_evidence(run, artifact, SHA, "42", "84")
        m.candidate_evidence({**run, "event": "workflow_dispatch"}, artifact, SHA, "42", "84")
        for changes in ({"head_repository": {"id": 99}}, {"head_sha": "b"*40},
                        {"head_branch": "topic"}, {"event": "pull_request"}, {"path": "other"},
                        {"conclusion": "failure"}, {"status": "in_progress"}, {"run_attempt": 2}):
            with self.subTest(run=changes), self.assertRaises(ValueError):
                m.candidate_evidence({**run, **changes}, artifact, SHA, "42", "84")
        for changes in ({"id": 85}, {"expired": True}, {"digest": None}, {"name": "other"},
                        {"workflow_run": {**source, "head_sha": "b"*40}},
                        {"workflow_run": {**source, "repository_id": 99}},
                        {"workflow_run": {**source, "id": 43}}):
            with self.subTest(artifact=changes), self.assertRaises(ValueError):
                m.candidate_evidence(run, {**artifact, **changes}, SHA, "42", "84")

    def test_draft_resume(self):
        draft = {"draft": True, "prerelease": False, "target_commitish": SHA,
                 "tag_name": "v0.1.0", "name": "IaC Stack MCP and IaC Policy Gate MCP v0.1.0",
                 "body": "notes\n", "assets": []}
        self.assertEqual(m.draft_assets([draft], SHA, "0.1.0", "notes"), [])
        asset = {"id": 1, "name": "SHA256SUMS", "state": "uploaded"}
        self.assertEqual(m.draft_assets([{**draft, "assets": [asset]}], SHA, "0.1.0", "notes"), ["SHA256SUMS"])
        for changes in ({"draft": False}, {"target_commitish": "b"*40}, {"prerelease": True},
                        {"body": "changed"}, {"tag_name": "v0.2.0"},
                        {"assets": [asset, asset]}, {"assets": [{**asset, "name": "extra"}]},
                        {"assets": [{**asset, "state": "starter"}]}):
            with self.subTest(draft=changes), self.assertRaises(ValueError):
                m.draft_assets([{**draft, **changes}], SHA, "0.1.0", "notes")

    def test_missing_failed_stale_manual(self):
        path = ".github/workflows/stack.yml"
        run = {"head_sha":SHA,"head_branch":"main","event":"push","conclusion":"success","path":path}
        with self.assertRaises(ValueError): m.push_evidence({"workflow_runs":[]}, SHA, path)
        for invalid in ({"head_sha":"b"*40},{"conclusion":"failure"},{"event":"workflow_dispatch"},{"head_branch":"dev"},{"path":"other"}):
            with self.assertRaises(ValueError): m.push_evidence({"workflow_runs":[{**run,**invalid}]}, SHA, path)
    def test_qualification_lane(self):
        run = {"head_sha":SHA,"head_branch":"main","event":"workflow_dispatch","conclusion":"success","path":".github/workflows/stack-kind.yml","display_title":"Stack Kind released "+SHA}
        m.qualification_evidence(run,SHA)
        with self.assertRaises(ValueError): m.qualification_evidence({**run,"display_title":"Stack Kind candidate "+SHA},SHA)
    def test_archives_and_mismatch(self):
        with tempfile.TemporaryDirectory() as d:
            root = Path(d)
            checks = []
            for name in ("iacstack-mcp","iac-policy-gate-mcp"):
                path=root/(name+"_v0.1.0_linux_amd64.tar.gz")
                path.write_bytes(name.encode())
                checks.append(hashlib.sha256(path.read_bytes()).hexdigest()+"  "+path.name)
            (root/"SHA256SUMS").write_text("\n".join(checks)+"\n")
            m.archives(root,"0.1.0")
            (root/"extra").write_text("unexpected")
            with self.assertRaises(ValueError): m.archives(root,"0.1.0")
            (root/"extra").unlink()
            path.write_bytes(b"changed")
            with self.assertRaises(ValueError): m.archives(root,"0.1.0")
            with self.assertRaises(ValueError): m.archives(root,"0.2.0")
    def test_stack_only_release(self):
        name = "iacstack-mcp_v0.2.0_linux_amd64.tar.gz"
        gate = "iac-policy-gate-mcp_v0.2.0_linux_amd64.tar.gz"
        self.assertEqual(m.expected_archives("0.2.0", True), {name})
        for v in ("0.1.0", "0.2.1", "latest"):
            with self.assertRaises(ValueError):
                m.expected_archives(v, True)
        draft = dict(draft=True, prerelease=False, tag_name="v0.2.0", name="IaC Stack MCP v0.2.0",
                     body="notes", target_commitish=SHA, assets=[dict(name=name,state="uploaded",id=2)])
        self.assertEqual(m.draft_assets([draft], SHA, "0.2.0", "notes", True), [name])
        for change in (dict(assets=[dict(name=gate,state="uploaded",id=3)]),
                       dict(name="IaC Stack MCP and IaC Policy Gate MCP v0.2.0"),
                       dict(target_commitish="b"*40), dict(draft=False), dict(body="changed")):
            with self.assertRaises(ValueError):
                m.draft_assets([{**draft, **change}], SHA, "0.2.0", "notes", True)
        with tempfile.TemporaryDirectory() as d:
            root = Path(d)
            (root/name).write_bytes(b"archive")
            (root/"SHA256SUMS").write_text(hashlib.sha256(b"archive").hexdigest() + "  " + name + "\n")
            m.archives(root, "0.2.0", True)
            (root/gate).write_bytes(b"forbidden")
            with self.assertRaises(ValueError):
                m.archives(root, "0.2.0", True)
            (root/gate).unlink()
            (root/name).write_bytes(b"changed")
            with self.assertRaises(ValueError):
                m.archives(root, "0.2.0", True)
        yml = (Path(__file__).resolve().parents[1]/".github/workflows/release.yml").read_text()
        self.assertIn('stack-archives dist "$version"', yml)
        self.assertIn('stack-draft "$GITHUB_SHA"', yml)
        self.assertNotIn('iac-policy-gate-mcp_', yml)
        self.assertIn('contents/stack/VERSION?', yml)
        self.assertIn('contents/stack/RELEASE.md?', yml)
