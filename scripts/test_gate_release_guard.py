import hashlib
import json
from pathlib import Path
import subprocess
import tempfile
import unittest

import gate_release_guard as g

SHA="a"*40
DIG="b"*64

class GateReleaseGuardTests(unittest.TestCase):
    def test_manifest_requires_new_official_version(self):
        with tempfile.TemporaryDirectory() as d:
            path=Path(d)/"manifest.json"
            valid=dict(schema=1,tag="v1.3.0",commit=SHA,checksumsSha256=DIG,archiveSha256=DIG,binarySha256=DIG)
            path.write_text(json.dumps(valid))
            self.assertEqual(g.manifest(path),valid)
            release=dict(tag_name=valid["tag"],draft=False,prerelease=False,published_at="2026-12-28",
                assets=[dict(name="SHA256SUMS",state="uploaded",digest="sha256:"+DIG),
                        dict(name="iac-policy-gate_v1.3.0_linux_amd64.tar.gz",state="uploaded",digest="sha256:"+DIG)])
            g.upstream(valid,release,{"sha":SHA})
            for changed in (dict(draft=True),dict(prerelease=True),dict(tag_name="v1.2.1"),dict(assets=[]),
                            dict(assets=[{**release["assets"][0],"digest":"sha256:"+"c"*64},release["assets"][1]])):
                with self.assertRaises(ValueError):
                    g.upstream(valid,{**release,**changed},{"sha":SHA})
            with self.assertRaises(ValueError):
                g.upstream(valid,release,{"sha":"c"*40})
            for changed in (dict(tag="v1.2.1"),dict(tag="v1.1.0"),dict(archiveSha256="bad"),
                            dict(schema=2),dict(extra=True),dict(commit="dev")):
                path.write_text(json.dumps({**valid,**changed}))
                with self.assertRaises((ValueError,TypeError)):
                    g.manifest(path)

    def test_candidate_cannot_reuse_stack_or_stale_run(self):
        repo={"id":5,"full_name":"iacstack/iacstack-mcp"}
        run=dict(repository=repo,head_repository=repo,head_sha=SHA,head_branch="main",event="push",
                 status="completed",conclusion="success",path=g.WORKFLOW,id=1,run_attempt=2)
        source=dict(id=1,repository_id=5,head_repository_id=5,head_sha=SHA,head_branch="main")
        artifact=dict(id=2,expired=False,name=f"gate-mcp-linux-amd64-{SHA}-2",digest="sha256:"+DIG,workflow_run=source)
        g.candidate(run,artifact,SHA,"1","2")
        for changed in (dict(path=".github/workflows/release.yml"),dict(event="pull_request"),dict(head_sha="x"*40),
                        dict(head_branch="dev"),dict(run_attempt=1),dict(conclusion="failure")):
            with self.assertRaises(ValueError):
                g.candidate({**run,**changed},artifact,SHA,"1","2")
        for changed in (dict(name=f"mcp-linux-amd64-{SHA}-2"),dict(expired=True),dict(id=3),
                        dict(workflow_run={**source,"head_sha":"x"*40}),dict(digest="bad")):
            with self.assertRaises(ValueError):
                g.candidate(run,{**artifact,**changed},SHA,"1","2")

    def test_gate_only_draft_and_archive(self):
        asset=dict(name=g.ASSET,id=1,state="uploaded")
        draft=dict(draft=True,prerelease=False,target_commitish=SHA,tag_name=g.TAG,name=g.TITLE,body="reviewed\n",assets=[asset])
        self.assertEqual(g.draft_assets([draft],SHA,"reviewed"),[g.ASSET])
        for changed in (dict(tag_name="v0.2.0"),dict(draft=False),dict(body="changed"),dict(assets=[asset,asset]),
                        dict(assets=[{**asset,"name":"iacstack-mcp_v0.2.0_linux_amd64.tar.gz"}])):
            with self.assertRaises(ValueError):
                g.draft_assets([{**draft,**changed}],SHA,"reviewed")
        with tempfile.TemporaryDirectory() as d:
            root=Path(d)
            arc=root/g.ASSET
            arc.write_bytes(b"bytes")
            (root/"SHA256SUMS").write_text(hashlib.sha256(b"bytes").hexdigest()+"  "+g.ASSET+"\n")
            g.archives(root)
            extra=root/"iacstack-mcp_v0.2.0_linux_amd64.tar.gz"
            extra.write_bytes(b"stack")
            with self.assertRaises(ValueError):
                g.archives(root)
            extra.unlink()
            arc.write_bytes(b"changed")
            with self.assertRaises(ValueError):
                g.archives(root)

    def test_workflow_promotes_without_build_or_latest(self):
        root=Path(__file__).resolve().parents[1]
        yml=(root/".github/workflows/gate-release.yml").read_text()
        stage,publish=yml.split("  publish:\n    if:",1)
        self.assertIn("steps.scope.outputs.stage == 'true'",stage)
        self.assertIn("official-source-map",stage)
        self.assertIn("GATE_PACKAGE_SERVER",stage)
        self.assertIn("release-upstream.json",stage)
        self.assertIn("--release-gate",stage)
        self.assertIn("approved_artifact_sha256",publish)
        self.assertIn("approved_checksums_sha256",publish)
        self.assertIn("scripts/gate_release_guard.py candidate",publish)
        self.assertIn("scripts/inspect_gate_package.py",publish)
        self.assertIn("--latest=false",publish)
        self.assertIn("v0.2.0",publish)
        self.assertNotIn("--clobber",publish)
        self.assertNotIn("scripts/package.sh",publish)
        self.assertNotIn("go build",publish)
        self.assertNotIn("--latest\n",publish)
        if not (root/"policy-gate/release-upstream.json").exists():
            with tempfile.TemporaryDirectory() as d:
                dist=Path(d)/"must-not-exist"
                proc=subprocess.run(["bash","scripts/package.sh",dist,"--release-gate"],cwd=root,
                                    capture_output=True)
                self.assertNotEqual(proc.returncode,0)
                self.assertFalse(dist.exists())

if __name__=="__main__":
    unittest.main()
