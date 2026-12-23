"""Exercise the actual packaged DLL through the BAS C ABI, without a desktop session."""

import base64
from concurrent.futures import ThreadPoolExecutor
import ctypes as c
import hashlib
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import subprocess
import tempfile
import threading
import time
import unittest
import zipfile

ROOT = Path(__file__).resolve().parents[1]
VERSION = (ROOT / "version.txt").read_text().strip()
ARCHIVE = ROOT / f"dist/CurlPro-BAS-{VERSION}.zip"
RESIZE = c.CFUNCTYPE(c.c_void_p, c.c_int, c.c_void_p)


class Endpoint(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_GET(self):
        if self.path == "/slow":
            time.sleep(3)
            return
        data = self.rfile.read(int(self.headers.get("Content-Length", 0)))
        self.send_response({"/redirect": 302, "/missing": 404}.get(self.path, 200))
        if self.path == "/redirect":
            self.send_header("Location", "/done")
        if self.path == "/set":
            self.send_header("Set-Cookie", "fruit=apple; Path=/")
        if self.path == "/fundata":
            self.send_header("Accept-CH", "dpr")
        self.send_header("X-Example", "ok")
        self.end_headers()
        if self.path == "/echo":
            self.wfile.write(data)
        else:
            self.wfile.write(json.dumps(dict(self.headers.items())).encode())

    do_POST = do_GET
    do_PUT = do_GET
    do_PATCH = do_GET
    do_DELETE = do_GET
    do_OPTIONS = do_GET
    do_HEAD = do_GET


def load(path):
    dll = c.CDLL(str(path))
    ptr = c.c_void_p
    flag = c.POINTER(c.c_ubyte)
    for name in ("StartDll", "StartThread"):
        getattr(dll, name).argtypes = []
        getattr(dll, name).restype = ptr
    for name in ("EndDll", "EndThread", "IddleThread"):
        getattr(dll, name).argtypes = [ptr]
        getattr(dll, name).restype = None
    dll.Call.argtypes = [c.c_char_p, RESIZE, ptr, ptr, ptr, c.c_uint, flag, flag]
    dll.Call.restype = None
    return dll


def call(dll, instance, thread, data, stop=None):
    output = None

    @RESIZE
    def resize(length, target):
        nonlocal output
        output = c.create_string_buffer(length)
        return c.addressof(output)

    flag = c.c_ubyte(0) if stop is None else stop
    failed = c.c_ubyte(1)
    dll.Call(json.dumps(data, ensure_ascii=False).encode(), resize, None, instance,
             thread, 1, c.byref(flag), c.byref(failed))
    if failed.value or output is None:
        raise RuntimeError("Native ABI failure")
    return json.loads(output.raw)


class LoaderTests(unittest.TestCase):
    def test_bas_probe_does_not_start_go(self):
        # Qt probes modules and immediately unloads them, sometimes from two
        # different paths. Never initialize Go during that cycle.
        kernel = c.WinDLL("kernel32", use_last_error=True)
        for func in (kernel.LoadLibraryW, kernel.GetModuleHandleW):
            func.argtypes = [c.c_wchar_p]
            func.restype = c.c_void_p
        kernel.FreeLibrary.argtypes = [c.c_void_p]
        kernel.FreeLibrary.restype = c.c_int
        path = ROOT / "dist/CurlPro/curlpro_bas64.dll"
        for _ in range(128):
            h = kernel.LoadLibraryW(str(path))
            self.assertTrue(h, c.get_last_error())
            try:
                self.assertFalse(kernel.GetModuleHandleW("curlpro_core64.dll"))
            finally:
                self.assertTrue(kernel.FreeLibrary(h))
            self.assertFalse(kernel.GetModuleHandleW(str(path)))


class ModuleTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.lib = load(ROOT / "dist/CurlPro/curlpro_bas64.dll")
        cls.instance = cls.lib.StartDll()
        cls.server = ThreadingHTTPServer(("127.0.0.1", 0), Endpoint)
        threading.Thread(target=cls.server.serve_forever, daemon=True).start()
        cls.url = f"http://127.0.0.1:{cls.server.server_port}"

    @classmethod
    def tearDownClass(cls):
        cls.server.shutdown()
        cls.server.server_close()
        cls.lib.EndDll(cls.instance)

    def setUp(self):
        self.thread = self.lib.StartThread()
        self.addCleanup(self.lib.EndThread, self.thread)

    def run_op(self, op, **args):
        res = call(self.lib, self.instance, self.thread, dict(op=op, **args))
        self.assertTrue(res["ok"], res)
        return res

    def get(self, path, **args):
        return self.run_op("request", method="GET", url=self.url + path, **args)

    def headers(self, **args):
        return {k.lower(): v for k, v in json.loads(self.get("/", **args)["body"]).items()}

    def test_archive(self):
        digest = hashlib.sha256(ARCHIVE.read_bytes()).hexdigest()
        self.assertEqual(digest, ARCHIVE.with_suffix(".zip.sha256").read_text().split()[0])
        with zipfile.ZipFile(ARCHIVE) as z:
            self.assertEqual(len(z.namelist()), len(set(z.namelist())))
            for name in z.namelist():
                self.assertTrue(name.startswith("CurlPro/"))
                self.assertEqual(z.read(name), (ROOT / "dist" / name).read_bytes())
            self.assertEqual([n for n in z.namelist() if n.endswith(".dll")], [
                "CurlPro/curlpro_bas64.dll", "CurlPro/curlpro_core64.dll", "CurlPro/curlpro_panel64.dll"])

    def test_versions_and_profiles(self):
        meta = self.run_op("version")
        self.assertEqual(meta["module"], VERSION)
        self.assertIn("github.com/int3re/curlpro v" + meta["core"] + "\n", (ROOT / "go.mod").read_text())
        names = self.run_op("profiles")["profiles"]
        expected = [json.loads(p.read_bytes())["name"] for p in (ROOT / "assets/profiles").glob("*.json")]
        self.assertEqual(sorted(names), sorted(expected))
        self.assertEqual(meta["count"], len(names))
        self.assertGreaterEqual(len(names), 416)
        for profile in names:
            self.run_op("configure", profile=profile)

    def test_private_browser_profile(self):
        names = self.run_op("profiles")["profiles"]
        for action in ("configure", "settings"):
            preset = {"name": "Мой профиль", "based_on": "chrome-158-windows",
                      "headers": {"user_agent": "CurlPro-Local/" + action}}
            data = json.dumps({"profile": preset, "notes": ["[[LITERAL]]"]}, ensure_ascii=False)
            reply = self.run_op(action, profile="random", browserpreset=data)
            self.assertEqual(reply["profile"], preset["name"])
            self.assertFalse(reply["random"])
            self.assertEqual(self.headers()["user-agent"], "CurlPro-Local/" + action)
            for bad in ["{}", '{"based_on":"unknown"}', data + " " * (1 << 20)]:
                rejected = call(self.lib, self.instance, self.thread, dict(op=action, browserpreset=bad))
                self.assertFalse(rejected["ok"])
                self.assertNotIn("LITERAL", rejected["error"])
            self.assertEqual(self.headers()["user-agent"], "CurlPro-Local/" + action)
        self.assertEqual(self.run_op("profiles")["profiles"], names)
        for path in (ROOT / "assets/profiles").glob("*.json"):
            profile = self.run_op("configure", browserpreset=path.read_text(encoding="utf-8"))
            self.assertEqual(profile["profile"], path.stem)

    def test_fundata_import(self):
        source = (ROOT / "tests/fundata.json").read_text(encoding="utf-8")
        for action in ("settings", "configure"):
            p = self.run_op(action, browserpreset=source)
            self.assertEqual(p["profile"], "chrome-159-windows-fundata")
            res = self.get("/fundata")
            self.assertEqual(json.loads(res["body"])["User-Agent"], "Test (Windows NT 10.0) Chrome/159.0.0.0")
            bad = json.loads(source)
            bad["ciphers"] = "invalid"
            refused = call(self.lib, self.instance, self.thread, dict(op=action, browserpreset=json.dumps(bad)))
            self.assertFalse(refused["ok"])
            self.assertIn("ciphers", refused["error"])
            self.assertEqual(self.headers()["user-agent"], "Test (Windows NT 10.0) Chrome/159.0.0.0")

    def test_ech_mldsa(self):
        # Compile the loopback fixture from the same pinned module as the DLL.
        # The server uses Go's standard TLS implementation and ephemeral keys.
        with tempfile.TemporaryDirectory() as temp:
            folder = Path(temp)
            exe = folder / "stand.exe"
            subprocess.run(["go", "test", "-c", "-o", str(exe),
                            "github.com/curlpro/curlpro/internal/client"], cwd=ROOT, check=True)
            proc = subprocess.Popen([str(exe), "-test.run=^TestECHWithMLDSA$", "-test.timeout=2m"],
                                    env=dict(os.environ, CURLPRO_BAS_ECH_STAND=temp))
            try:
                deadline = time.monotonic() + 15
                while True:
                    self.assertIsNone(proc.poll(), "TLS stand stopped during startup")
                    try:
                        stand = json.loads((folder / "stand.json").read_bytes())
                        break
                    except (FileNotFoundError, PermissionError, json.JSONDecodeError):
                        if time.monotonic() >= deadline:
                            self.fail("TLS stand startup timed out")
                        time.sleep(.05)
                self.check_tls_stand(stand)
            finally:
                (folder / "stop").touch()
                try:
                    proc.wait(timeout=10)
                except subprocess.TimeoutExpired:
                    proc.kill()
                    proc.wait()
                    raise
            self.assertEqual(proc.returncode, 0)

    def check_tls_stand(self, stand):
        preset = json.loads((ROOT / "tests/fundata.json").read_bytes())
        preset.update(ech="hard", sig_hash_algs="mldsa44,mldsa65,mldsa87,rsa_pss_rsae_sha256")
        for action in ("settings", "configure"):
            for size, key_bytes in (("44", 1312), ("65", 1952), ("87", 2592)):
                dns = {"dnsoverhttps": stand["doh"]} if size == "65" else {"preferreddns": stand["dns"]}
                self.run_op(action, browserpreset=json.dumps(preset), cacert=stand["ca"],
                            clientcert=stand["cert" + size], clientkey=stand["key" + size], **dns)
                host = "ml" + size + ".test"
                response = self.run_op("request", method="GET", url=f"https://{host}:{stand['port']}/")
                self.assertEqual(json.loads(response["body"]), dict(
                    ech=True, sni=host, h2=True, tls13=True, client=key_bytes, resumed=False))
            for host, message in (("wrong.test", "certificate"), ("missing.test", "ECH")):
                result = call(self.lib, self.instance, self.thread, dict(
                    op="request", method="GET", url=f"https://{host}:{stand['port']}/"))
                self.assertFalse(result["ok"])
                self.assertIn(message, result["error"])

    def test_random_device(self):
        source = (ROOT / "dist/CurlPro/internal/CurlPro_Settings_interface.js").read_text(encoding="utf-8")
        start = source.index('{"name":"Settings","version":')
        menu, _ = json.JSONDecoder().raw_decode(source[start:])
        catalog = menu["devices"]
        for action in ("configure", "settings"):
            for protocol in ("auto", "h3", "http1"):
                selected = self.run_op(action, profile="random", sessionprotocol=protocol, device="stale")
                self.assertTrue(selected["random"])
                names = catalog["groups"][catalog["index"][selected["profile"]]]
                self.assertIn(selected["device"], names)
        manual = self.run_op("settings", profile=selected["profile"], device="random")
        self.assertFalse(manual["random"])
        self.assertEqual(manual["profile"], selected["profile"])
        self.assertIn(manual["device"], names)

    def test_interactive_menu(self):
        module = ROOT / "dist/CurlPro"
        data = self.run_op("version")
        profiles = sorted(self.run_op("profiles")["profiles"])
        for action in ("Version", "Profiles", "Examples", "CheckUpdates", "Settings", "Configure"):
            source = (module / f"internal/CurlPro_{action}_interface.js").read_text(encoding="utf-8")
            start = source.index('{"name":"' + action + '","version":')
            menu, _ = json.JSONDecoder().raw_decode(source[start:])
            self.assertEqual(menu["version"], data["module"])
            self.assertEqual(menu["profiles"], profiles)
            self.assertEqual(sorted(menu["order"]), list(range(len(profiles))))
            self.assertTrue(set(menu["latest"]).issubset(profiles))
            self.assertEqual(len(set(menu["latest"])), len(menu["latest"]))
            self.assertEqual('data-cp-random aria-pressed' in source, menu["picker"])
            if not menu["picker"]:
                self.assertIn(f'<strong>{data["core"]}</strong>', source)
                self.assertIn(f'<strong>{data["count"]}</strong>', source)
            if action == "Settings":
                catalog = menu["devices"]
                for name, index in catalog["index"].items():
                    self.run_op("settings", profile=name, device=catalog["groups"][index][0])

    def test_http_and_redirects(self):
        response = self.get("/redirect", protocol="http1")
        self.assertEqual(response["status"], 200)
        self.assertEqual(response["url"], self.url + "/done")
        self.assertIn("1", response["protocol"])
        self.assertIn(["ok"], response["headers"].values())
        self.run_op("configure", redirects=False, timeout=5)
        self.assertEqual(self.get("/redirect")["status"], 302)
        self.assertEqual(self.get("/missing")["status"], 404)

    def test_text_and_binary(self):
        for method in ["POST", "PUT", "PATCH"]:
            for encoding, body in [("utf8", "Привет BAS!\n🐍"), ("base64", base64.b64encode(bytes(range(256))).decode())]:
                r = self.run_op("request", url=self.url + "/echo", method=method, body=body, encoding=encoding)
                self.assertEqual(r["body"], body)
        for method in ["DELETE", "OPTIONS", "HEAD"]:
            r = self.run_op("request", url=self.url + "/", method=method)
            self.assertEqual(r["status"], 200)

    def test_headers_and_reset(self):
        self.run_op("setheader", name="X-Test", value="session")
        self.assertEqual(self.headers()["x-test"], "session")
        self.assertEqual(self.headers(headers='{"X-Test":"single"}')["x-test"], "single")
        self.run_op("clearheaders")
        self.assertNotIn("x-test", self.headers())
        self.get("/set")
        self.lib.IddleThread(self.thread)
        self.assertIn("fruit=apple", self.headers()["cookie"])
        self.run_op("reset")
        self.assertNotIn("cookie", self.headers())

    def test_concurrent_threads(self):
        def run(i):
            ptr = self.lib.StartThread()
            try:
                def invoke(**kwargs):
                    return call(self.lib, self.instance, ptr, kwargs)
                invoke(op="setheader", name="X-Id", value=str(i))
                result = invoke(op="request", method="GET", url=self.url + "/")
                return {k.lower(): v for k, v in json.loads(result["body"]).items()}["x-id"]
            finally:
                self.lib.EndThread(ptr)
        with ThreadPoolExecutor(4) as pool:
            self.assertEqual(list(pool.map(run, range(16))), list(map(str, range(16))))

    def test_bad_arguments(self):
        for data in [dict(op="configure", profile="invalid"), dict(op="configure", timeout=-1),
                     dict(op="unsupported"), dict(op="setheader", name="x", value="a\nb"),
                     dict(op="request", method="GET", headers="[]"),
                     dict(op="request", method="GET", headers='{"Key":null}'),
                     dict(op="request", method="GET", protocol="invalid")]:
            result = call(self.lib, self.instance, self.thread, data)
            self.assertFalse(result["ok"])
            self.assertTrue(result["error"])

    def test_response_and_clients(self):
        self.run_op("client", index="3")
        response = self.get("/redirect")
        self.assertEqual(self.run_op("getstatus")["status"], 200)
        self.assertEqual(self.run_op("url")["url"], self.url + "/done")
        self.assertEqual(self.run_op("content")["body"], response["body"])
        self.assertEqual(self.run_op("getheaders")["headers"], response["headers"])
        self.assertEqual(self.run_op("getheader", name="x-EXAMPLE")["value"], "ok")
        self.assertEqual(self.run_op("getheader", name="X-Example", headerid="1")["value"], "")
        self.run_op("seterror", text="sample")
        self.assertTrue(self.run_op("waserror")["failed"])
        self.run_op("client", index="2")
        self.assertFalse(self.run_op("waserror")["failed"])
        self.assertIsNone(self.run_op("getstatus")["status"])
        self.run_op("client", index="3")
        self.assertEqual(self.run_op("error")["message"], "sample")
        bad = call(self.lib, self.instance, self.thread, dict(op="request", method="GET", url="invalid"))
        self.assertFalse(bad["ok"])
        self.assertIsNone(self.run_op("content")["body"])
        self.assertTrue(self.run_op("waserror")["failed"])
        self.get("/missing")
        self.assertFalse(self.run_op("waserror")["failed"])

    def test_cookie_snapshots(self):
        self.get("/set")
        saved = self.run_op("savecookies", snapshot="first")
        self.assertNotIn("apple", json.dumps(saved))
        self.run_op("reset")
        self.assertNotIn("cookie", self.headers())
        self.run_op("restorecookies", snapshot="first", mode="replace")
        self.assertIn("fruit=apple", self.headers()["cookie"])
        self.run_op("client", index="1")
        self.assertFalse(call(self.lib, self.instance, self.thread, dict(op="restorecookies", snapshot="first"))["ok"])

    def test_project_preference(self):
        name = "curlpro_pref_theme"
        data = dict(op="frombrowser", origin=self.url, name=name,
                    page=json.dumps(dict(origin=self.url, name=name, value="dark", found=True)))
        self.assertTrue(call(self.lib, self.instance, self.thread, data)["ok"])
        result = self.run_op("tobrowser", origin=self.url, name=name)
        self.assertIn("curlpro_pref_theme=dark", result["preference"])
        for change in (dict(origin="https://example.com"), dict(name="unrelated"), dict(page="{}")):
            self.assertFalse(call(self.lib, self.instance, self.thread, data | change)["ok"])

    def test_stop(self):
        flag = c.c_ubyte(0)
        timer = threading.Timer(0.15, setattr, args=(flag, "value", 1))
        timer.start()
        self.addCleanup(timer.cancel)
        start = time.monotonic()
        result = call(self.lib, self.instance, self.thread,
                      dict(op="request", method="GET", url=self.url + "/slow"), flag)
        self.assertFalse(result["ok"])
        self.assertLess(time.monotonic() - start, 2)
        self.assertEqual(self.get("/")["status"], 200)

    def test_browser_cookie_import(self):
        export = [
            dict(name="session_id",value="test-only",domain="127.0.0.1",path="/",httpOnly=True,session=True,expires=-1),
            dict(name="empty",value="",domain="127.0.0.1",path="/",session=True),
            dict(name="scoped",value="nested",domain="127.0.0.1",path="/nested")
        ]
        result = self.run_op("frombrowser",allcookies=True,page=json.dumps(dict(cookies=export)))
        self.assertEqual(result["count"],3)
        self.assertNotIn("test-only",json.dumps(result))
        cookies = self.headers()["cookie"]
        self.assertIn("session_id=test-only",cookies)
        self.assertIn("empty=",cookies)
        self.assertNotIn("scoped",cookies)
        self.run_op("frombrowser",allcookies=True,cookiemode="replace",page="[]")
        self.assertNotIn("cookie",self.headers())

    def test_browser_partition_isolation(self):
        common = dict(name="chip", domain="127.0.0.1", path="/", sameSite="None")
        export = [
            dict(common, value="same", partitionKey=dict(topLevelSite="http://127.0.0.1", hasCrossSiteAncestor=False)),
            dict(common, value="cross", partitionKey=dict(topLevelSite="http://127.0.0.1", hasCrossSiteAncestor=True)),
            dict(common, value="opaque-site", partitionKeyOpaque=True),
            dict(common, value="nonce", partitionKeyOpaque=False),
            dict(name="plain", value="kept", domain="127.0.0.1", path="/"),
        ]
        result = self.run_op("frombrowser", allcookies=True, page=json.dumps(export))
        self.assertEqual((result["count"], result["partitioned"], result["opaque"]), (5, 4, 2))
        for mode, value in [("same-site", "same"), ("cross-site", "cross")]:
            cookies = self.headers(cookiepartitionmode=mode, cookiepartitionsite="http://127.0.0.1")["cookie"]
            self.assertIn("chip=" + value, cookies)
            self.assertIn("plain=kept", cookies)
            self.assertNotIn("opaque-site", cookies)
            self.assertNotIn("nonce", cookies)
        self.assertEqual(self.run_op("savecookies", snapshot="parts")["count"], 5)
        self.run_op("reset")
        self.assertEqual(self.run_op("restorecookies", snapshot="parts")["count"], 5)
        self.assertNotIn("nonce", self.headers()["cookie"])


if __name__ == "__main__":
    unittest.main(verbosity=2)
