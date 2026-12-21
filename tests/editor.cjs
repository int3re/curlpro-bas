// Load the real BAS template engine if available, or its pinned npm counterpart in CI.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const _ = require(process.env.BAS_UNDERSCORE || "underscore");
const root = path.join(__dirname, "../dist/CurlPro");
const read = file => fs.readFileSync(path.join(root, file), "utf8");
const manifest = JSON.parse(read("manifest.json"));
const dll = manifest.dll[0];

assert.equal(_.VERSION, "1.3.3");
assert.equal(manifest.actions.length, 31);
assert.equal(new Set(manifest.actions.map(a => a.name)).size, 31);
assert.ok(fs.existsSync(path.join(root, dll.filename64)));
assert.equal(manifest.name, "CurlPro");

for (const action of manifest.actions) {
  const values = {};
  const code = action.code[0];
  const constructors = {
    "#input_constructor": "<% record(obj) %>",
    "#variable_constructor": "<% record(obj) %>",
    "#back": "",
    ["#" + code.name]: read(code.file),
  };
  global.$ = selector => ({html: () => constructors[selector]});
  global._ = _;
  global.tr = text => {
    assert.ok(manifest.localize[text].ru);
    return text;
  };
  global.record = field => { values[field.id] = field; };
  _.template(read(action.interface))({});
  if (values.Profile) {
    assert.ok(values.Profile.variants.length >= 416);
    assert.ok(values.Profile.variants.some(x => x.value === values.Profile.value_string));
  }

  let script;
  const inputs = {Url: "http://localhost/test", Body: "Текст '\"\\\n", Name: "X-Test"};
  if (values.Origin) inputs.Name = "curlpro_pref_theme";
  const editor = {
    _, $, tr, action, DisableIfAdd: false, loader: {GetAdditionalData: () => ""},
    $el: {find: id => ({val: () => values[id.slice(1)].default_variable})},
    Invalid: msg => assert.fail(msg),
    GetInputConstructorValue: id => {
      const value = inputs[id] || values[id].value_string;
      return {original: value, updated: JSON.stringify(value)};
    },
    Normalize: x => x, BrowserAutomationStudio_SaveControls: () => "",
    BrowserAutomationStudio_Append: (_, text) => { script = text; },
  };
  vm.runInNewContext("(function(){\n" + read(action.select) + "\n}).call(this)", editor);
  assert.ok(script);
  assert.ok(!script.includes("<%"));
  const invoke = asyncCall => (lib, fn, json) => {
    assert.equal(lib, dll.name);
    assert.equal(dll.exportlist.find(x => x.name === fn).isasync, asyncCall);
    const input = JSON.parse(json);
    if (input.op === "configure") {
      assert.equal(input.timeout, 30);
      assert.equal(input.redirects, true);
    }
    if (input.op === "request") {
      assert.equal(input.url, inputs.Url);
      if (values.Body) assert.equal(input.body, inputs.Body);
    }
    if (input.op === "frombrowser") {
      const pref = JSON.parse(input.page);
      assert.equal(pref.value, "blue");
      assert.equal(pref.name, inputs.Name);
    }
    return JSON.stringify({ok:true, origin:"https://example.com",preference:"curlpro_pref_theme=green; Path=/"});
  };
  let pageResult;
  const page = {location:{origin:"https://example.com"},document:{cookie:"curlpro_pref_theme=blue"}};
  const runtime = {
    page: () => ({script: code => { pageResult = vm.runInNewContext(code, page); }}),
    native_async: invoke(true), native: invoke(false),
    _result: () => pageResult || '{"ok":true,"body":"Тест","status":201}',
    fail: msg => assert.fail(msg),
  };
  // BAS adds ! to suspend an async call. The test callback replies synchronously.
  const source = script.replace(/\)!\s*\n/g, ");\n");
  vm.runInNewContext(source, runtime);
  if (action.name === "CurlPro_RestoreBrowserCookies") assert.equal(pageResult, "ok");
  if (values.Status && values.Url) {
    assert.equal(runtime.VAR_CURLPRO_STATUS, 201);
    assert.equal(runtime.VAR_CURLPRO_CONTENT, "Тест");
    runtime._result = () => '{"ok":false,"error":"timeout"}';
    vm.runInNewContext(source, runtime);
    assert.equal(runtime.VAR_CURLPRO_STATUS, 0);
    assert.equal(runtime.VAR_CURLPRO_CONTENT, "");
    assert.equal(runtime.VAR_CURLPRO_ERROR, "timeout");
  }
  console.log("OK", action.name);
}
