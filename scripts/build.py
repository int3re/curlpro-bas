"""Build the Windows x64 module from the exact Go dependency in go.mod."""

import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import struct
import subprocess
import zipfile
import zlib

from actions import DEFAULT, generate
from menu import fundata_page
import panel_build

ROOT = Path(__file__).resolve().parents[1]
DIST = ROOT / "dist"
MODULE = DIST / "CurlPro"
CORE = "github.com/curlpro/curlpro"
ORIGIN = "github.com/int3re/curlpro"
VERSION = (ROOT / "version.txt").read_text().strip()


def go(*args):
    return subprocess.check_output(["go", *args], text=True, encoding="utf-8").strip()


def icon():
    # A C and two teal strokes on a dark square, RGBA PNG.
    def chunk(name, content):
        return (struct.pack(">I", len(content)) + name + content +
                struct.pack(">I", zlib.crc32(name + content)))

    def pixel(x, y):
        r2 = (x - 30)**2 + (y - 31.5)**2
        if max(0, abs(x - 31.5) - 21)**2 + max(0, abs(y - 31.5) - 21)**2 > 110:
            return bytes(4)
        if 14**2 <= r2 < 22**2 and (x < 32 or abs(y - 31.5) > 10):
            return bytes((245, 249, 253, 255))
        if (24 <= y < 30 and 30 <= x <= 56) or (34 <= y < 40 and 30 <= x <= 47):
            return bytes((47, 230, 198, 255))
        return bytes((11, 32 + y // 2, 65 + y // 2, 255))

    rows = b"".join(b"\0" + b"".join(pixel(x, y) for x in range(64)) for y in range(64))
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", 64, 64, 8, 6, 0, 0, 0)) +
            chunk(b"IDAT", zlib.compress(rows)) + chunk(b"IEND", b""))


def profiles():
    info = json.loads(go("mod", "download", "-json", CORE))
    pin = json.loads(go("mod", "edit", "-json"))
    version = next(dep["Version"] for dep in pin["Require"] if dep["Path"] == CORE)
    if info["Path"] != ORIGIN or version != info["Version"]:
        raise ValueError("curlPro origin or version mismatch")
    lib = Path(info["Dir"])
    dest = ROOT / "assets/profiles"
    if dest.exists():
        shutil.rmtree(dest)
    dest.mkdir()
    records = {}
    for path in sorted((lib / "profiles").glob("*.json")):
        record = json.loads(path.read_bytes())
        name = record["name"]
        if not re.fullmatch(r"[a-zA-Z0-9._-]+", name) or name in records:
            raise ValueError(f"Unexpected profile name {name!r}")
        records[name] = record
        shutil.copyfile(path, dest / path.name)
    if DEFAULT not in records:
        raise ValueError("Invalid profile set")
    return lib, version, sorted(records), device_catalog(records)


def device_catalog(records):
    # Match the core's based_on rules. An explicit [] clears inherited devices.
    # Share identical lists across profiles to keep the toolbox template small.
    groups, indexes = {}, {}
    for name in sorted(records):
        source, seen = name, set()
        while source:
            if source not in records or source in seen:
                raise ValueError(f"Invalid profile inheritance for {name}")
            seen.add(source)
            row = records[source]
            if row.get("devices") is not None:
                devices = tuple(d["name"] for d in row["devices"])
                if devices:
                    indexes[name] = groups.setdefault(devices, len(groups))
                break
            source = row.get("based_on")
    return dict(index=indexes, groups=list(groups))


def licenses(lib):
    shutil.copyfile(ROOT / "LICENSE", MODULE / "LICENSE")
    shutil.copyfile(lib / "NOTICE", MODULE / "NOTICE")
    deps = go("list", "-tags", "nofoxio", "-deps", "-f", "{{with .Module}}{{.Dir}}{{end}}", ".")
    files = [("Go", Path(go("env", "GOROOT")) / "LICENSE")]
    files += [(p.parent.relative_to(lib).as_posix(), p) for p in sorted((lib / "third_party").rglob("LICENSE"))]
    for folder in sorted(set(deps.splitlines())):
        path = Path(folder)
        if path not in (lib, ROOT):
            files.extend((path.name, p) for p in sorted(path.glob("LICENSE*")) if p.is_file())
    with (MODULE / "THIRD_PARTY.txt").open("w", encoding="utf-8") as f:
        f.write("\n----- Qt 5.6.0 (headers, dynamic linking to Studio Qt) -----\n")
        f.write("Copyright (C) The Qt Company Ltd and other contributors\n" + panel_build.URL + "\n")
        with zipfile.ZipFile(panel_build.ARCHIVE) as qt:
            f.write(qt.read(panel_build.BASE + "/LICENSE.LGPLv21").decode("utf-8"))
        for name, path in files:
            f.write(f"\n----- {name} -----\n{path.read_text(encoding='utf-8')}\n")


def manifest(names, core, devices):
    major, minor = map(int, VERSION.split("."))
    actions, localize = generate(MODULE / "internal", names, VERSION, core.removeprefix("v"), devices)
    dll = dict(name="curlprobas", filename32="", filename64="curlpro_bas64.dll",
               startdllfunction="StartDll", enddllfunction="EndDll",
               startthreadfunction="StartThread", endthreadfunction="EndThread",
               iddlefunction="IddleThread",
               exportlist=[dict(name=name, isasync=isasync, waitinfinite=True, workfunction="Call")
                           for name, isasync in (("call", True), ("sync_call", False))])
    data = dict(name="CurlPro", major_version=major, minor_version=minor, api_version=1,
                developer_name="int3re", developer_site="https://github.com/int3re/curlpro-bas",
                developer_email="", icon="icon.png", is_autogenerated=True,
                info=dict(en="curlPro HTTP client with configurable browser profiles",
                          ru="HTTP-клиент curlPro с конфигурируемыми профилями браузеров"),
                description="HTTP requests with curlPro", description_small=dict(en="CurlPro HTTP-Client", ru="CurlPro HTTP-Client"),
                languages=[], modules=[], embeddeddata=[], engine=[], browser=[], depends=[],
                actions=actions, localize=localize, dll=[dll])
    (MODULE / "manifest.json").write_text(json.dumps(data, ensure_ascii=False, indent=2), encoding="utf-8")
    (MODULE / "icon.png").write_bytes(icon())
    (MODULE.parent / "Fundata-to-curlPro.html").write_text(fundata_page(names), encoding="utf-8")


def main():
    os.chdir(ROOT)
    os.environ["CGO_ENABLED"] = "1"
    if go("env", "GOOS", "GOARCH").splitlines() != ["windows", "amd64"]:
        raise RuntimeError("The BAS module requires Windows x64")
    if not re.fullmatch(r"[1-9][0-9]*\.(0|[1-9][0-9]*)", VERSION):
        raise ValueError("Expected BAS version major.minor")
    lib, core, names, devices = profiles()
    print(f"CurlPro BAS {VERSION}, curlPro {core}, {len(names)} profiles", flush=True)
    subprocess.run(["go", "mod", "verify"], check=True)
    if MODULE.exists():
        shutil.rmtree(MODULE)
    MODULE.mkdir(parents=True)
    manifest(names, core, devices)
    subprocess.run(["go", "build", "-tags", "nofoxio", "-trimpath", "-buildvcs=false",
                    "-buildmode=c-shared", "-ldflags", f"-s -w -X main.version={VERSION}",
                    "-o", str(MODULE / "curlpro_core64.dll"), "."], check=True)
    (MODULE / "curlpro_core64.h").unlink()
    subprocess.run([go("env", "CC"), "-std=c11", "-Wall", "-Wextra", "-Werror", "-Os", "-s", "-shared",
                    "bridge/bas.c", "-o", str(MODULE / "curlpro_bas64.dll")], check=True)
    panel_build.build(ROOT / "bridge/panel.cpp", MODULE / "curlpro_panel64.dll")
    licenses(lib)
    archive = DIST / f"CurlPro-BAS-{VERSION}.zip"
    with zipfile.ZipFile(archive, "w", zipfile.ZIP_DEFLATED, compresslevel=9) as z:
        for file in sorted(MODULE.rglob("*")):
            if file.is_file():
                entry = zipfile.ZipInfo(file.relative_to(DIST).as_posix())
                z.writestr(entry, file.read_bytes(), compress_type=zipfile.ZIP_DEFLATED, compresslevel=9)
    digest = hashlib.sha256(archive.read_bytes()).hexdigest()
    archive.with_suffix(".zip.sha256").write_text(f"{digest}  {archive.name}\n", encoding="ascii")
    print(f"{archive.name}  SHA256 {digest}")


if __name__ == "__main__":
    main()
