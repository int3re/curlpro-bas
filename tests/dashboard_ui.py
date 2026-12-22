"""Exercise the embedded page using an actual module, loopback HTTP and Chrome."""
import base64
import json
import os

from playwright.sync_api import expect, sync_playwright
from test_dll import ROOT, call, load


def test_dashboard():
    lib = load(ROOT / "dist/CurlPro/curlpro_bas64.dll")
    instance = lib.StartDll()
    thread = lib.StartThread()

    def run(op, **args):
        reply = call(lib, instance, thread, dict(op=op, **args))
        assert reply["ok"], reply.get("error")
        return reply.get("value")

    try:
        cases = {
            "/projects": ('{"workspace":"BAS","items":[1,2],"ready":true}', "application/json"),
            "/markup": ("<h2>Example</h2><script>window.injected=true</script>", "text/html"),
            "/xml": ("<tasks><item>check</item></tasks>", "application/xml"),
            "/form": ("a=one+two&b=test", "text/plain"),
            "/data": (base64.b64encode(b"decoded").decode(), "text/plain"),
            "/items": ('{"workspace":"BAS","items":[1,2,3],"ready":false}', "application/json"),
        }
        base = run("mock", toolmode="http", items=json.dumps(
            [dict(path=p, body=b, type=m) for p, (b, m) in cases.items()]))
        address = run("monitor", toolmode="start", capturebodies=True, maxrows=25, memorymib=4)
        for path in cases:
            run("request", method="GET", url=base + path + "?source=fixture")
        with sync_playwright() as pw:
            browser = pw.chromium.launch(channel=os.environ.get("TEST_BROWSER", "chrome"))
            page = browser.new_page(viewport={"width": 1140, "height": 650})
            page.set_default_timeout(6000)
            errors = []
            page.on("pageerror", lambda e: errors.append(str(e)))
            page.goto(address)
            version = (ROOT / "version.txt").read_text(encoding="utf-8").strip()
            expect(page.locator("header > small")).to_have_text(version)
            page.wait_for_selector("#list button")
            assert page.locator("#list button").count() == len(cases)
            page.click("#pause")
            page.click("#list .address .address")
            page.click("#pin")

            def mode(key, expected):
                page.select_option("#mode", key)
                page.locator("#view").get_by_text(expected, exact=False).first.wait_for()

            mode("pretty", "workspace")
            page.screenshot(path=str(ROOT / "dist/CurlPro-112-monitor.png"))
            mode("tree", "items")
            mode("hex", "7b 22")
            mode("time", "TLS")
            for path, key, expected in (("/markup", "html", "Example"), ("/xml", "xml", "<item>"),
                                        ("/form", "url", "one two"), ("/data", "base64", "decoded"),
                                        ("/projects", "diff", "projects")):
                page.locator("#list .address .address").filter(has_text=path).click()
                mode(key, expected)
            assert not page.evaluate("!!window.injected")
            page.click("#sent")
            mode("raw", "GET")
            page.click("#recv")
            assert "workspace" in page.locator("#view").inner_text()
            page.locator("#list .active button").click()
            page.click("#fav")
            assert page.locator("#list button").count() == 1
            page.click("#clear")
            page.fill("#q", "workspace")
            expect(page.locator("#list button")).to_have_count(2)
            with page.expect_download() as downloaded:
                page.click("#har")
            data = downloaded.value.path().read_text(encoding="utf-8")
            log = json.loads(data)["log"]
            assert log["creator"]["version"] == version
            assert len(log["entries"]) == 2
            assert not any(w in data for w in ("workspace", "fixture", "projects", "items"))
            assert not errors, errors
            browser.close()
        print("Dashboard passed with live DLL, loopback, Chrome and HAR export")
    finally:
        lib.EndThread(thread)
        lib.EndDll(instance)


if __name__ == "__main__":
    test_dashboard()
