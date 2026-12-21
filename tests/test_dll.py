"""Exercise the actual packaged DLL through the BAS C ABI, without a desktop session."""

import base64
from concurrent.futures import ThreadPoolExecutor
import ctypes as c
import hashlib
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
from pathlib import Path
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
            self.assertEqual([n for n in z.namelist() if n.endswith(".dll")], ["CurlPro/curlpro_bas64.dll"])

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


if __name__ == "__main__":
    unittest.main(verbosity=2)
