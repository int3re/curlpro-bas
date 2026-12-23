"""Verify the report produced by the real BAS integration project."""
import base64
import json
from pathlib import Path
import re
import sys

project = Path(sys.argv[1]).resolve()
assert project.suffix == ".xml", "Expected the generated test XML"
source = project.with_suffix(".jsonl")
rows = [json.loads(line) for line in source.read_text(encoding="utf-8-sig").splitlines() if line.strip()]
failed = [row.get("name") for row in rows if row.get("ok") is not True]
assert not failed, f"Failed BAS checks: {failed}"
assert len(rows) == 267 and rows[0]["name"] == "start" and rows[-1]["name"] == "finish", "Incomplete BAS report"
xml = project.read_text(encoding="utf-8-sig")
blocks = [json.loads(base64.b64decode(raw))["s"] for raw in re.findall(r"/\*Dat:([A-Za-z0-9+/=]+)\*/", xml)]
manifest = json.loads((Path(__file__).resolve().parents[1] / "dist/CurlPro/manifest.json").read_bytes())
actions = {a["name"] for a in manifest["actions"]}
assert len(blocks) == 538 and len(actions) == 47 and actions.issubset(blocks), "Incomplete action coverage"
downloads = list(project.parent.glob(project.stem + "-download-*.bin"))
assert downloads and all(p.read_bytes() == bytes(range(256)) * 512 for p in downloads), "Incorrect downloaded data"
print(f"BAS passed {len(rows)} checks, {len(actions)} actions, {len(blocks)} blocks, {len(downloads)} downloads")
