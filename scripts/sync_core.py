"""Advance the Go pin and BAS minor version together for stable curlPro releases."""

import argparse
import json
from pathlib import Path
import re
import subprocess

CORE = "github.com/curlpro/curlpro"
ORIGIN = "github.com/int3re/curlpro"


def parse(tag):
    if not re.fullmatch(r"v(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)", tag):
        raise ValueError(f"Expected a stable version, received {tag!r}")
    return tuple(map(int, tag[1:].split(".")))


def sync(tag):
    mod = json.loads(subprocess.check_output(["go", "mod", "edit", "-json"]))
    current = next(dep["Version"] for dep in mod["Require"] if dep["Path"] == CORE)
    if parse(tag) <= parse(current):
        print(f"Already using {current}, latest release {tag}")
        return
    version = Path("version.txt")
    major, minor = map(int, version.read_text().strip().split("."))
    subprocess.run(["go", "mod", "edit", f"-require={CORE}@{tag}",
                    f"-replace={CORE}={ORIGIN}@{tag}"], check=True)
    subprocess.run(["go", "mod", "tidy"], check=True)
    version.write_text(f"{major}.{minor + 1}\n", encoding="ascii", newline="\n")
    print(f"curlPro {current} -> {tag}, BAS {major}.{minor + 1}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("tag")
    sync(parser.parse_args().tag)
