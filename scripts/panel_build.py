"""Build the optional Studio panel adapter against the Qt version used by BAS."""

import hashlib
import ctypes
import os
from pathlib import Path
import re
import subprocess
import zipfile

ROOT = Path(__file__).resolve().parents[1]
CACHE = ROOT / "dist" / "qt"
ARCHIVE = CACHE / "qtbase-5.6.0.zip"
BASE = "qtbase-opensource-src-5.6.0"
URL = "https://download.qt.io/archive/qt/5.6/5.6.0/submodules/" + BASE + ".zip"
SHA = "753c9a0742dc837aa051086318d0d183e684962b84fae79c807fbe820c62ea69"


def headers():
    CACHE.mkdir(parents=True, exist_ok=True)
    if not ARCHIVE.exists() or hashlib.sha256(ARCHIVE.read_bytes()).hexdigest() != SHA:
        partial = ARCHIVE.with_suffix(".part")
        subprocess.run(["curl.exe", "--fail", "--silent", "--show-error", "--location",
                        "--retry", "3", "--max-time", "240", "--output", str(partial), URL], check=True)
        if hashlib.sha256(partial.read_bytes()).hexdigest() != SHA:
            raise RuntimeError("Qt 5.6.0 source archive checksum mismatch")
        partial.replace(ARCHIVE)
    inc = CACHE / BASE / "include"
    if not (CACHE / "ready").exists():
        with zipfile.ZipFile(ARCHIVE) as z:
            for path in z.namelist():
                if path.endswith(".h") or "/include/" in path:
                    z.extract(path, CACHE)
        (CACHE / "ready").touch()
    (inc / "QtCore/qconfig.h").write_text('#include "qconfig-dist.h"\n', encoding="ascii")
    (inc / "QtCore/qfeatures.h").write_text("// Full desktop Qt build\n", encoding="ascii")
    return inc


def environment():
    if os.environ.get("VSCMD_ARG_TGT_ARCH") == "x64":
        return os.environ.copy()
    vswhere = Path(os.environ["ProgramFiles(x86)"]) / "Microsoft Visual Studio/Installer/vswhere.exe"
    paths = subprocess.check_output([vswhere, "-latest", "-products", "*", "-requires",
                                     "Microsoft.VisualStudio.Component.VC.Tools.x86.x64",
                                     "-property", "installationPath"], text=True).strip()
    if not paths:
        raise RuntimeError("Install Visual Studio C++ x64 build tools")
    vcvars = Path(paths) / "VC/Auxiliary/Build/vcvars64.bat"
    settings = subprocess.check_output(f'call "{vcvars}" >nul && set', shell=True)
    return dict(line.split("=", 1) for line in settings.decode("mbcs").splitlines() if "=" in line and not line.startswith("="))


def build(source, target):
    inc = headers()
    env = environment()
    compiler = Path(next(v for k, v in env.items() if k.lower() == "vctoolsinstalldir")) / "bin/Hostx64/x64"

    def run(*cmd):
        return subprocess.check_output([compiler / cmd[0], *cmd[1:]], cwd=CACHE, env=env,
                                       encoding="mbcs", errors="replace", stderr=subprocess.STDOUT)

    try:
        diagnostics = ["/DCURLPRO_PANEL_DIAGNOSTICS"] if os.environ.get("CURLPRO_PANEL_DIAGNOSTICS") == "1" else []
        run("cl.exe", "/nologo", "/c", "/O2", "/EHsc", "/std:c++17", "/utf-8", "/MT", "/DQT_NO_DEBUG", *diagnostics,
            "/DQT_CORE_LIB", "/DQT_GUI_LIB", "/DQT_WIDGETS_LIB", "/DWIN32", "/I"+str(inc),
            "/DQT_VERSION_MAJOR=5", "/DQT_VERSION_MINOR=6", "/DQT_VERSION_PATCH=0",
            "/Fopanel.obj", str(source.resolve()))
        # The host provides the Qt DLLs. Only import the public symbols used
        # by this translation unit. No Qt runtime is shipped with the module.
        symbols = run("dumpbin.exe", "/symbols", "panel.obj")
        exports = {"Qt5Core": set(), "Qt5Widgets": set(), "Qt5Gui": set()}
        # Receiver's vtable references QObject virtual functions through
        # their link thunks, without the __imp_ prefix.
        exports["Qt5Core"].update(re.findall(r"UNDEF.*?\|\s+(\?\w+@QObject@@\S+)", symbols))
        widgets = r"QApplication|QWidget|QTableWidget(Item)?|QTableView|QPlainTextEdit|QTextEdit|QLabel|QLineEdit|QPushButton|QAbstractButton|QCheckBox|QBoxLayout|QHBoxLayout|QVBoxLayout|QLayout|QLayoutItem"
        exports["Qt5Widgets"].update(m[0] for m in re.findall(r"UNDEF.*?\|\s+(\?\w+@(" + widgets + r")@@\S+)", symbols))
        for name in re.findall(r"UNDEF.*?\|\s+__imp_(\?\S+|qVersion)(?=\s|$)", symbols):
            dll = "Qt5Core"
            if re.search(r"(?:@|\?\?[01])(" + widgets + r")@@", name):
                dll = "Qt5Widgets"
            elif re.search(r"(?:@|\?\?[01])(QGuiApplication|QDesktopServices|QClipboard|QTextCursor|QTextDocument|QTextOption)@@", name):
                dll = "Qt5Gui"
            exports[dll].add(name)
        libs = []
        for dll, names in exports.items():
            if not names:
                continue
            (CACHE / (dll + ".def")).write_text("LIBRARY " + dll + ".dll\nEXPORTS\n" + "\n".join(sorted(names)) + "\n", encoding="ascii")
            run("lib.exe", "/nologo", "/machine:x64", "/def:" + dll + ".def", "/out:" + dll + ".lib")
            libs.append(dll + ".lib")
        run("link.exe", "/dll", "/nologo", "panel.obj", "/out:" + str(target.resolve()), "/implib:panel.lib", *libs)
        # A link against generated import libraries cannot detect a symbol
        # assigned to the wrong Qt DLL. Verify against installed Studio when
        # available, before packaging; CI builders need only the Qt headers.
        runtime = Path(os.environ.get("APPDATA", "")) / "BrowserAutomationStudio/apps/31.3.4"
        if (runtime / "Qt5Widgets.dll").is_file():
            with os.add_dll_directory(str(runtime.resolve())):
                for dll, names in exports.items():
                    library = ctypes.WinDLL(str(runtime / (dll + ".dll")))
                    for name in names:
                        getattr(library, name)
                ctypes.WinDLL(str(target.resolve()))
            print("Panel imports verified against installed BAS 31.3.4", flush=True)
    except subprocess.CalledProcessError as e:
        print(e.output[:3000])
        raise
