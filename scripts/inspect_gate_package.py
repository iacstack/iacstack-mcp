"""Verify and extract only the exact Gate archive, safely, for installed tests."""
import hashlib
from pathlib import Path
import sys
import tarfile

from gate_release_guard import archives, ASSET, VERSION
from release_guard import require

def digest(path):
    with path.open("rb") as f:
        return hashlib.file_digest(f,"sha256").hexdigest()

def extract(directory, destination, commit, tree, channel):
    archives(directory)
    require(channel in ("gate-release", "local-development"), "invalid expected Gate channel")
    dest=Path(destination)
    require(not dest.exists(), "destination must be new")
    rootname=ASSET.removesuffix(".tar.gz")
    with tarfile.open(Path(directory)/ASSET,"r:gz") as t:
        members=t.getmembers()
        require(len(members)<=128 and len({m.name for m in members})==len(members) and
                all((m.isdir() or m.isfile()) and (m.name==rootname or m.name.startswith(rootname+"/"))
                    and m.size<=128<<20 and all(p not in ("..","") for p in m.name.split("/"))
                    for m in members), "unsafe Gate archive contents")
        dest.mkdir(mode=0o700)
        t.extractall(dest,filter="data")
    root=dest/rootname
    expected={"server":"iac-policy-gate-mcp","version":"v"+VERSION,"commit":commit,"platform":"linux/amd64",
              "component":"policy-gate","tree":tree,"channel":channel}
    build=(root/"BUILD").read_text().splitlines()
    require(len(build)==len(expected) and dict(line.split("=",1) for line in build)==expected, "Gate BUILD identity mismatch")
    require((root/"policy-gate/VERSION").read_text().strip()==VERSION and (root/"LICENSE").stat().st_size>0
            and (root/"THIRD_PARTY_NOTICES.txt").stat().st_size>0,"missing version/notices")
    require((root/"DEVELOPMENT.txt").exists()==(channel=="local-development"), "Gate channel marker mismatch")
    require((root/"policy-gate/release-upstream.json").exists()==(channel=="gate-release"), "upstream manifest missing or local candidate mislabelled")
    if channel=="gate-release":
        reviewed=Path(__file__).resolve().parents[1]/"policy-gate"
        require((root/"policy-gate/release-upstream.json").read_bytes()==(reviewed/"release-upstream.json").read_bytes()
                and (root/"RELEASE.md").read_bytes()==(reviewed/"RELEASE.md").read_bytes(), "Gate archive upstream manifest or release notes mismatch")
    bins=["bin/gate-console","bin/iac-policy-gate-mcp"]
    require((root/"BINARIES.sha256").read_text().splitlines()==[digest(root/name)+"  "+name for name in bins], "Gate binary digest mismatch")
    return root

if __name__=="__main__":
    print(extract(*sys.argv[1:]))
