"""Simulate an earlier pin and update to the real, locally tested release."""

import json
from pathlib import Path
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / "scripts/sync_core.py"
CORE = "github.com/curlpro/curlpro"
ORIGIN = "github.com/int3re/curlpro"


def mod(path):
    return json.loads(subprocess.check_output(["go", "mod", "edit", "-json"], cwd=path))


def test_sync():
    pin = next(dep["Version"] for dep in mod(ROOT)["Require"] if dep["Path"] == CORE)
    with tempfile.TemporaryDirectory() as work:
        path = Path(work)
        (path / "main.go").write_text(f'package main\nimport _ "{CORE}"\nfunc main(){{}}\n')
        (path / "go.mod").write_text(f"module localtest\ngo 1.27.0\nrequire {CORE} v0.0.0\n"
                                     f"replace {CORE} => {ORIGIN} v0.0.0\n")
        version = path / "version.txt"
        version.write_text("1.9\n")
        for tag in [pin, pin, "v0.0.0"]:
            subprocess.run([sys.executable, SCRIPT, tag], cwd=path, check=True)
            data = mod(path)
            assert version.read_text().strip() == "1.10"
            assert {d["Path"]: d["Version"] for d in data["Require"]}[CORE] == pin
            assert data["Replace"][0]["New"] == {"Path": ORIGIN, "Version": pin}
        invalid = subprocess.run([sys.executable, SCRIPT, pin + "-beta"], cwd=path, capture_output=True)
        assert invalid.returncode != 0 and b"Expected a stable version" in invalid.stderr


if __name__ == "__main__":
    test_sync()
