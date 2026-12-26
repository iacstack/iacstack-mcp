"""Offline tests for development component identities."""
from pathlib import Path
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]


class ComponentVersions(unittest.TestCase):
    def test_independent_versions(self):
        subprocess.run(["bash", "scripts/version.sh", "check"], cwd=ROOT, check=True)
        for module, expected in [((), "0.1.0"), (("policy-gate",), "0.1.0"), (("stack",), "0.2.0")]:
            with self.subTest(module=module):
                value = subprocess.check_output(["bash", "scripts/version.sh", "print", *module],
                                                cwd=ROOT, text=True)
                self.assertEqual(value, expected + "\n")

    def test_joint_package_cannot_relabel_stack(self):
        with tempfile.TemporaryDirectory() as root:
            dist = Path(root) / "dist"
            attempt = subprocess.run(["bash", "scripts/package.sh", dist], cwd=ROOT,
                                     capture_output=True, text=True)
            self.assertNotEqual(attempt.returncode, 0)
            self.assertIn("Joint packaging requires matching component versions.", attempt.stderr)
            self.assertFalse(dist.exists())
