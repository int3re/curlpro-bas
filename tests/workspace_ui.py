"""Render built BAS interfaces in Chrome with the same template engine as BAS."""
import html
import json
import os
from pathlib import Path

from playwright.sync_api import expect, sync_playwright

ROOT = Path(__file__).resolve().parents[1]
MODULE = ROOT / "dist/CurlPro"
NODE = ROOT / "tests/node_modules"
MANIFEST = json.loads((MODULE / "manifest.json").read_text(encoding="utf-8"))
ENGINE = os.environ.get("BAS_UNDERSCORE")

# Only stub the native form constructors. All behavior under test comes from
# the generated interface, including timers after a saved block was reopened.
RENDER = r"""({template,localize,values})=>{
    window.tr=s=>localize[s].ru;
    window.control=f=>{
        const div=$("<div>").addClass("input-group");
        $("<label>").addClass("input-group-addon").text(f.description||f.title).appendTo(div);
        const box=$(f.use_textarea?"<textarea>":"<input>").attr("id",f.id).appendTo(div);
        if(typeof f.checked==="boolean"){
            box.attr("type","checkbox");
            if(values[f.id]??f.checked)box.attr("checked","checked");
        }else{
            let v=values[f.id]??f.value_string??f.value_number??f.default_variable??"";
            if(f.use_textarea)box.text(v);else box.attr("value",v);
        }
        for(const v of f.variants||[])$("<a>").addClass("variant")
            .attr({"data-result":f.id,"data-variant":v}).appendTo(div);
        $("<span>").attr("data-selector-id",f.id).text(f.default_selector||"string").appendTo(div);
        return div[0].outerHTML;
    };
    $("body").empty();
    for(let id of ["input_constructor","variable_constructor","checkbox","checkbox_inline","back","block_start","block_end"]){
        $("<script>").attr({type:"text/template",id}).text(/^(back|block_)/.test(id)?"":"<%=control(obj)%>").appendTo("body");
    }
    $("body").append(_.template(template)({}));
}"""


def test_forms():
    with sync_playwright() as pw:
        browser = pw.chromium.launch(channel=os.environ.get("TEST_BROWSER", "chrome"))
        page = browser.new_page(viewport={"width": 900, "height": 640})
        page.set_default_timeout(4000)
        errors = []
        page.on("pageerror", lambda e: errors.append(str(e)))
        page.add_script_tag(path=str(Path(ENGINE).with_name("jquery-2.1.3.min.js")
                                     if ENGINE else NODE / "jquery/dist/jquery.min.js"))
        page.add_script_tag(path=str(ENGINE or NODE / "underscore/underscore-min.js"))

        def render(name, **values):
            a = next(a for a in MANIFEST["actions"] if a["name"] == "CurlPro_" + name)
            page.evaluate(RENDER, dict(template=(MODULE / a["interface"]).read_text(encoding="utf-8"),
                                       localize=MANIFEST["localize"], values=values))
            page.wait_for_selector("[data-cp-ready]" if name in ("Settings", "Configure", "Profiles") else ".cp-chip")
            assert not errors, errors

        def chip(text):
            page.get_by_role("button", name=text, exact=True).first.click()

        page.set_viewport_size({"width": 744, "height": 466})
        render("Profiles")
        search = page.locator("[data-cp-search]")
        search.fill("brave windows")
        items = page.locator("[data-cp-list] button")
        assert items.count() > 1
        versions = [item.get_attribute("data-cp-name") for item in items.all()]
        numbers = [tuple(map(int, key.split("-")[1].split("."))) for key in versions]
        assert numbers == sorted(numbers, reverse=True)
        search.press("ArrowDown")
        expect(items.first).to_be_focused()
        page.keyboard.press("ArrowDown")
        expect(items.nth(1)).to_be_focused()
        page.keyboard.press("ArrowUp")
        page.keyboard.press("ArrowUp")
        expect(search).to_be_focused()
        chip("Последние версии")
        expect(items).to_have_count(1)
        expect(items.first).to_have_attribute("data-cp-name", versions[0])
        chip("Android")
        expect(items).to_have_count(0)
        search.fill("okhttp")
        assert items.count() > 0
        assert all("android" in b.get_attribute("data-cp-name") for b in items.all())
        for action in ("Settings", "Configure"):
            render(action, Profile="random")
            panel = page.locator(".cp-import")
            expect(panel).to_be_hidden()
            export = (ROOT / "tests/fundata.json").read_text(encoding="utf-8")
            saved = ('<!doctype html><script>window.untrusted=true</script>'
                     '<div id="presetOutput" data-raw="' + html.escape(export) + '"></div>')
            def paste(target, text):
                return page.locator(target).evaluate("""(el, text) => {
                    const data = new DataTransfer();
                    data.setData("text/plain", text);
                    return el.dispatchEvent(new ClipboardEvent("paste",
                        {bubbles:true, cancelable:true, clipboardData:data}));
                }""", text)
            assert paste("#Profile", "chrome-159-windows")  # normal paste not intercepted
            assert not paste("[data-cp-quick]", "{}")
            expect(page.locator("#UseBrowserPreset")).not_to_be_checked()
            expect(page.locator("[data-cp-note]")).to_be_visible()
            assert not paste("[data-cp-quick]", export)
            expect(panel).to_be_visible()
            expect(page.locator("#UseBrowserPreset")).to_be_checked()
            expect(panel.locator("output")).to_contain_text("Fundata →")
            panel.locator("summary").click()
            expect(panel.locator("[data-cp-stats]")).to_contain_text("131072")
            expect(panel.locator("[data-cp-stats]")).to_contain_text("ECH · grease")
            tls = json.loads(export)
            tls.update(ech="hard", sig_hash_algs="mldsa44,mldsa65,mldsa87")
            assert not paste("#BrowserPreset", json.dumps(tls))
            expect(panel.locator("[data-cp-stats]")).to_contain_text("ECH · hard")
            expect(panel.locator("[data-cp-stats]")).to_contain_text("ML-DSA · 44, 65, 87")
            for name in ("ClientCert", "ClientKey", "CACert", "PreferredDNS", "DNSOverHTTPS"):
                expect(page.locator("#" + name)).to_have_count(1)
            assert not paste("#BrowserPreset", export)
            assert not paste("#BrowserPreset", '<div id="presetOutput"></div>')
            expect(panel.locator("#BrowserPreset")).to_have_value(export)
            expect(panel.locator("output")).to_contain_text("Сохранён прежний ввод")
            page.uncheck("#UseBrowserPreset")
            expect(page.locator("#Profile")).to_have_value("random")
            assert not paste("#Profile", saved)
            expect(panel.locator("#BrowserPreset")).to_have_value(export)
            assert not page.evaluate("window.untrusted")
            chip("Очистить профиль")
            page.uncheck("#UseBrowserPreset")
            page.check("#UseBrowserPreset")
            expect(page.locator("[data-cp-random]")).to_be_hidden()
            expect(page.locator("#Profile")).to_be_hidden()
            editor = panel.locator("#BrowserPreset")
            status = panel.locator("output")
            chip("Пример профиля")
            expect(status).to_contain_text("local-test")
            expect(panel.locator("[data-cp-sample]")).to_be_hidden()
            raw = '{"profile":{"name":"Phone","based_on":"chrome-158-android"},"notes":[]}'
            editor.fill(raw)
            expect(status).to_contain_text("Phone ← chrome-158-android")
            if action == "Settings":
                assert page.locator("#CpDeviceList option").count() > 3
            with page.expect_file_chooser() as dialog:
                chip("Выбрать файл JSON")
            dialog.value.set_files(dict(name="bad.json", mimeType="application/json", buffer=b"{"))
            expect(status).to_contain_text("Сохранён прежний ввод")
            expect(editor).to_have_value(raw)
            editor.fill(export)
            expect(status).to_contain_text("Fundata → chrome-159-windows-fundata")
            expect(status).to_contain_text("TLS из Fundata")
            expect(status).to_contain_text("Динамических подсказок на клиент 10")
            editor.fill(export.replace("4:65536", "4:-1"))
            expect(status).to_contain_text("Проверьте параметры HTTP/2")
            with page.expect_file_chooser() as dialog:
                chip("Выбрать файл JSON")
            dialog.value.set_files(dict(name="fundata.txt", mimeType="text/plain", buffer=export.encode("utf-8-sig")))
            expect(status).to_contain_text("Fundata →")
            expect(editor).to_have_value(export)
            with page.expect_file_chooser() as dialog:
                chip("Выбрать файл JSON")
            dialog.value.set_files(dict(name="fundata.html", mimeType="text/html", buffer=saved.encode()))
            expect(panel.locator("#BrowserPreset")).to_have_value(export)
            expect(status).to_contain_text("Fundata →")
            assert not page.evaluate("window.untrusted")
            sample = '{"name":"<b>Мой ПК</b>","based_on":"chrome-158-windows"}'
            with page.expect_file_chooser() as dialog:
                chip("Выбрать файл JSON")
            dialog.value.set_files(dict(name="test.json", mimeType="application/json", buffer=sample.encode("utf-8-sig")))
            expect(status).to_contain_text("<b>Мой ПК</b>")
            expect(status.locator("b")).to_have_count(0)
            expect(editor).to_have_value(sample)
            page.uncheck("#UseBrowserPreset")
            expect(panel).to_be_hidden()
            expect(page.locator("#Profile")).to_have_value("random")
            render(action, UseBrowserPreset=True, BrowserPreset=sample)
            expect(status).to_contain_text("Мой ПК")
            chip("Очистить профиль")
            expect(editor).to_have_value("")
            panel.evaluate("""(node, text) => {
                const data = new DataTransfer();
                data.items.add(new File([text], "export.json"));
                node.dispatchEvent(new DragEvent("drop", {dataTransfer: data}));
            }""", raw)
            expect(editor).to_have_value(raw)
            editor.fill('{"http_version":"h2","tls":{"cipher_suite_ids":[]},"http2":{"sent_frames":[]}}')
            expect(status).to_contain_text("отчёт о соединении")
            page.locator(".cp-footer summary").filter(has_text="Справка").click()
            expect(page.locator(".cp-footer")).to_contain_text("dist/preset-check/chrome-local.json")
            editor.fill('{"based_on":"none"}')
            expect(status).to_contain_text("Нет такого")
            editor.fill('{"name":"chrome-158-windows","based_on":"chrome-158-windows"}')
            expect(status).to_contain_text("отличаться")
            editor.fill("я"*524289)
            expect(status).to_contain_text("1 МиБ")
        render("Settings")
        assist = page.locator(".cp-preset-assist")
        expect(assist).to_be_hidden()
        page.check("#CustomPresetEnabled")
        chip("Вставить пример")
        custom = page.locator("#CustomPreset")
        assert json.loads(custom.input_value())["Timeout"] == 45
        expect(assist.locator("output")).to_contain_text("верный")
        expect(assist.locator("button")).to_be_hidden()
        for value, hint in [('{"Profile":"missing"}', "Нет такого"), ("[]", "объект JSON"),
                            ("{", "синтаксис JSON"), (json.dumps({"x":"я"*33000}, ensure_ascii=False), "64 КиБ")]:
            custom.fill(value)
            expect(assist.locator("output[data-invalid]")).to_contain_text(hint)
        custom.fill("[[SETTINGS]]")
        expect(assist.locator("output")).to_contain_text("при выполнении")
        page.uncheck("#CustomPresetEnabled")
        expect(assist).to_be_hidden()
        expect(custom).to_have_value("[[SETTINGS]]")
        page.set_viewport_size({"width": 900, "height": 640})
        render("Reset")
        expect(page.locator(".cp-grid")).to_be_hidden()
        chip("Выборочно")
        chip("Заголовки")
        expect(page.locator("#Selection")).to_have_value("headers")
        chip("Выбрать всё")
        assert len(page.locator("#Selection").input_value().split(",")) == 26
        chip("Снять всё")
        expect(page.locator("#Selection")).to_have_value("")
        render("Tune", Selection="rate,base")
        expect(page.locator("#Patch")).to_be_hidden()
        page.locator(".cp-optional summary").click()
        expect(page.locator("#Patch")).to_be_visible()
        expect(page.locator("#PerMinute")).to_be_visible()
        expect(page.locator("#Timeout")).to_be_hidden()
        chip("Тайм-аут")
        expect(page.locator("#Timeout")).to_be_visible()
        chip("На один запрос")
        expect(page.locator("#Scope")).to_have_value("next")
        chip("Вернуть")
        expect(page.locator("#Timeout")).to_be_hidden()
        expect(page.locator("#Patch")).to_be_hidden()
        render("Tune", Selection="[[OPTIONS]]", Patch='{"timeout":3}')
        expect(page.locator("#Selection")).to_be_visible()
        expect(page.locator("#Patch")).to_be_visible()
        expect(page.get_by_role("button", name="Снять всё")).to_be_disabled()
        expect(page.get_by_role("button", name="Тайм-аут", exact=True)).to_be_disabled()
        render("Compose", Url="https://example.test/a?z=3#end", QueryPairs="x=2\nx=1")
        page.check("#SortQuery")
        expect(page.locator(".cp-preview")).to_have_text("https://example.test/a?x=2&x=1&z=3#end")
        chip("+ Параметр")
        inputs = page.locator(".cp-rows input")
        inputs.nth(4).fill("a")
        inputs.nth(5).fill("hello !")
        expect(page.locator(".cp-preview")).to_have_text("https://example.test/a?a=hello+%21&x=2&x=1&z=3#end")
        expect(page.locator("#QueryPairs")).to_have_value("x=2\nx=1\na=hello !")
        inputs.nth(4).fill("a=b")
        expect(inputs.nth(4)).to_have_value("a")
        expect(page.locator("#QueryPairs")).to_have_value("x=2\nx=1\na=hello !")
        expect(page.locator("#QueryPairs")).to_be_hidden()
        chip("Текст / JSON")
        expect(page.locator(".cp-rows")).to_be_hidden()
        page.fill("#QueryPairs", '{"page":1}')
        expect(page.get_by_role("button", name="+ Параметр", exact=True)).to_be_disabled()
        page.fill("#QueryPairs", "page=2")
        chip("Текст / JSON")
        expect(page.locator(".cp-rows input").last).to_have_value("2")
        render("Compose", QueryPairs="x=[[VALUE]]")
        expect(page.locator("#QueryPairs")).to_be_visible()
        expect(page.locator(".cp-rows")).to_be_hidden()
        render("Document", Document='{"test":1}')
        expect(page.locator("#Schema")).to_be_hidden()
        chip("Проверить")
        expect(page.locator("#Schema")).to_be_visible()
        chip("Дерево JSON")
        value = page.locator(".cp-json-tree input").first
        value.fill("9007199254740993")
        value.blur()
        expect(page.locator("#Document")).to_have_value('{"test":1}')
        expect(value).to_have_value("1")
        value.fill("2")
        value.blur()
        chip("В одну строку")
        expect(page.locator("#Document")).to_have_value('{"test":2}')
        large = '{"test":9007199254740993}'
        page.fill("#Document", large)
        chip("С отступами")
        expect(page.locator("#Document")).to_have_value(large)
        expect(page.locator('[data-cp-key="Document"] .cp-json-tree')).to_contain_text("точности")
        render("Listen")
        expect(page.locator("#Reconnects")).to_be_hidden()
        page.check("#AutoReconnect")
        expect(page.locator("#Reconnects")).to_be_visible()
        chip("Ждать")
        expect(page.locator("#Reconnects")).to_be_hidden()
        expect(page.locator("#WaitSeconds")).to_be_visible()
        render("Batch", Items="https://example.test/a")
        expect(page.locator(".cp-json-tools")).to_be_hidden()
        page.fill("#Items", '[{"url":"/b"}]')
        expect(page.locator(".cp-json-tools")).to_be_visible()
        chip("Запустить")
        expect(page.locator("#WaitSeconds")).to_be_hidden()
        chip("Первый успешный")
        expect(page.locator("#WaitSeconds")).to_be_visible()
        render("Monitor")
        expect(page.locator("#MemoryMiB")).to_be_hidden()
        chip("Запустить")
        expect(page.locator("#MemoryMiB")).to_be_visible()
        page.goto((ROOT / "dist/Fundata-to-curlPro.html").as_uri())
        save = page.locator("#save")
        expect(save).to_be_disabled()
        page.locator("#file").set_input_files(str(ROOT / "tests/fundata.json"))
        expect(save).to_be_enabled()
        with page.expect_download() as downloaded:
            save.click()
        doc = json.loads(downloaded.value.path().read_bytes())
        assert doc == json.loads((ROOT / "tests/fundata.json").read_bytes())
        page.fill("#source", "{}")
        expect(save).to_be_disabled()
        expect(page.locator("#result")).to_have_value("")
        assert not errors, errors
        browser.close()
    print("BAS workspace form controls and saved values passed in Chrome")


if __name__ == "__main__":
    test_forms()
