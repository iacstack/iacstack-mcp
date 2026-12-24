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
        for changes in ("stack-only", "gate-only", "shared-package", "docs-only"):
            for file in WORKFLOWS:
                with self.subTest(changes=changes, workflow=file):
                    yml = (root/".github"/"workflows"/file).read_text()
                    push = yml.split("  push:\n",1)[1].split("\npermissions:",1)[0].split("\n  workflow_dispatch:",1)[0]
                    self.assertIn("branches: [main]", push)
                    self.assertNotIn("paths:", push)
                    self.assertNotIn("paths-ignore:", push)
                    run = {"head_sha":SHA,"head_branch":"main","event":"push","conclusion":"success","path":".github/workflows/"+file}
                    m.push_evidence({"workflow_runs":[run]}, SHA, run["path"])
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
            path.write_bytes(b"changed")
            with self.assertRaises(ValueError): m.archives(root,"0.1.0")
            with self.assertRaises(ValueError): m.archives(root,"0.2.0")
