"""Collect notices for actual linked package trees, including Go vendored packages."""
import json
from pathlib import Path
import re
import subprocess
import sys

def go(*args):
    return subprocess.check_output(["go", *args], text=True).strip()

goroot = Path(go("env", "GOROOT"))
goversion = go("env", "GOVERSION")
packages = go("list", "-mod=readonly", "-deps", "-json=Dir,Module",
              "./cmd/...", "./examples/client")
decoder = json.JSONDecoder()
found = {}
legal = re.compile(r"(?:LICENSE|LICENCE|NOTICE|COPYING|PATENTS|COPYRIGHT)(?:[.-][a-z0-9.-]+)?", re.I)
position = 0
while position < len(packages):
    package, position = decoder.raw_decode(packages, position)
    while position < len(packages) and packages[position].isspace():
        position += 1
    folder, mod = package["Dir"], package.get("Module")
    if mod and mod.get("Main"):
        continue
    if mod and (mod.get("Replace") or not mod.get("Version")):
        sys.exit("Unexpected module replacement or version")
    name = mod["Path"] + "@" + mod["Version"] if mod else "Go@" + goversion
    root = Path(mod["Dir"]) if mod else goroot
    current = Path(folder)
    files = found.setdefault(name, {})
    while current.is_relative_to(root):
        for file in current.iterdir():
            if legal.fullmatch(file.name) and file.suffix.lower() != ".go" and file.is_file():
                if file.is_symlink():
                    sys.exit("Unexpected license symlink")
                files[str(file.relative_to(root))] = file
        if current == root:
            break
        current = current.parent
    else:
        sys.exit("Package outside module")

with Path(sys.argv[1]).open("x", encoding="utf-8") as out:
    out.write("Third-party software linked into the enclosed Go executables\n")
    for name, files in sorted(found.items()):
        if not any(Path(key).name.upper().startswith(("LICENSE", "LICENCE", "COPYING")) for key in files):
            sys.exit("Missing license for " + name)
        out.write("\n===== " + name + " =====\n")
        for key, file in sorted(files.items()):
            out.write("\n--- " + key + " ---\n" + file.read_text(encoding="utf-8") + "\n")
print("License records including Go:", len(found))
