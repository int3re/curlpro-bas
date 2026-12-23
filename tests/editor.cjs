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
const fundata = require("./fundata.json");

assert.equal(_.VERSION, "1.3.3");
assert.equal(manifest.actions.length, 47);
assert.equal(new Set(manifest.actions.map(a => a.name)).size, 47);
assert.ok(fs.existsSync(path.join(root, dll.filename64)));
assert.equal(manifest.name, "CurlPro");

for (const action of manifest.actions) {
  const values = {};
  const code = action.code[0];
  const constructors = {
    "#input_constructor": "<% record(obj) %>",
    "#variable_constructor": "<% record(obj) %>",
    "#checkbox": "<% record(obj) %>",
    "#checkbox_inline": "<% record(obj) %>",
    "#block_start": "<% enter(obj) %>",
    "#block_end": "<% leave() %>",
    "#back": "",
    ["#" + code.name]: read(code.file),
  };
  let depth = 0;
  const primary = [];
  global.enter = section => { assert.ok(section.name); depth++; };
  global.leave = () => { depth--; };
  global.$ = selector => ({html: () => constructors[selector], is: what => {
    assert.equal(what, ":checked");
    return values[selector.slice(1)].checked;
  }});
  global._ = _;
  global.tr = text => {
    assert.ok(manifest.localize[text].ru);
    return text;
  };
  global.record = field => {
    assert.ok(!values[field.id]);
    values[field.id] = field;
    if (depth === 0 && !field.id.endsWith("WindowHeight")) primary.push(field.id);
  };
  const form = _.template(read(action.interface))({});
  assert.equal(depth, 0);
  if (values.SaveOutputs || values.SaveDetails) {
    const key = values.SaveOutputs ? "SaveOutputs" : "SaveDetails";
    assert.equal(values[key].checked, false);
    // On edit, BAS restores saved values after rendering. An older block
    // has no opt-in flag and must keep writing to its original variables.
    const saved = global.record;
    const old = {};
    global.record = field => {old[field.id] = field;};
    global._GobalModel = {attributes:{isedit:true}};
    _.template(read(action.interface))({});
    delete global._GobalModel;
    global.record = saved;
    assert.equal(old[key].checked, true);
  }
  if (values.SaveOutputs && !values.Profile) {
    assert.match(form, /data-cp-latest/);
    assert.equal((form.match(/data-cp-tab="/g) || []).length, 4);
    assert.match(form, /data-cp-search/);
    assert.match(form, /data-cp-update/);
    assert.ok(form.includes(manifest.major_version + "." + manifest.minor_version));
    const core = fs.readFileSync(path.join(__dirname, "../go.mod"), "utf8").match(/github.com\/curlpro\/curlpro v([\d.]+)/)[1];
    assert.ok(form.includes(core));
    for (const f of Object.values(values).filter(f => f.default_variable)) {
      assert.equal(f.visible_if_checked, "SaveOutputs");
    }
  }
  if (values.GetContent) {
    assert.equal(values.Status.default_variable, "SAVED_STATUS");
    assert.equal(values.Content.default_variable, "SAVED_CONTENT");
    assert.equal(values.HeadersJson.default_variable, "SAVED_HEADERS");
    assert.equal(values.GetContent.checked, false);
    assert.equal(values.GetStatus.checked, true);
    assert.equal(values.GetHeaders.checked, false);
    assert.equal(values.SaveDetails.checked, false);
    values.SaveDetails.checked = true;
    assert.equal(values.ConnectTimeout.value_number, 5);
    assert.equal(values.ResponseTimeout.value_number, 60);
    assert.equal(values.Headers.use_textarea, true);
    assert.equal(values.Url.dont_use_col, true);
    assert.equal(values.Method.dont_use_col, true);
    values.GetContent.checked = true;
    values.Fail.checked = false;
  }
  if (action.name === "CurlPro_Proxy") assert.deepEqual(primary, ["Proxy", "ProxyType", "ProxyLogin", "ProxyPassword"]);
  if (action.name === "CurlPro_Content") assert.deepEqual(primary, ["ParseJson", "Content", "Charset", "LogOnly"]);
  if (action.name === "CurlPro_Settings") {
    assert.match(form, /data-cp-option/);
    assert.match(form, /CpDeviceList/);
    assert.equal((form.match(/data-cp-group="/g) || []).length, 12);
    assert.match(form, /data-cp-group="Defaults BaseAddress CommonQuery PerSecond PerMinute"/);
    assert.equal(values.InsecureSkipVerify.checked, false);
    assert.equal(values.CacheEnabled.checked, false);
    assert.equal(values.TrustEnv.checked, false);
    assert.equal(values.Cookies.checked, true);
    assert.equal(values.Resume.checked, true);
    assert.equal(values.CoreRetries.value_number, 0);
    assert.equal(values.DebugCharLimit.value_number, 10000);
    assert.equal(values.UseKeepAlive.checked, false);
    assert.equal(values.SelectedProfile.default_variable, "IMPERSONATE");
  }
  if (action.name === "CurlPro_ClientId") {
    assert.equal(values.Index.value_number, 0);
    assert.equal(values.Client.default_variable, "CURRENT_HTTPCLIENT_INDEX");
  }
  if (action.name === "CurlPro_GetHeader") {
    assert.deepEqual(primary, ["Name", "HeaderId", "Header", "LogOnly"]);
    assert.equal(values.HeaderId.value_number, -1);
    assert.equal(values.HeaderId.min_number, -1);
  }
  if (action.name === "CurlPro_WebsocketRecv") {
    assert.deepEqual(primary, ["Timeout", "WsOk", "Binary", "Frame"]);
    assert.equal(values.Timeout.value_number, 5);
    assert.equal(values.WsOk.default_variable, "WS_FRAME_READY");
    assert.equal(values.Binary.default_variable, "WS_FRAME_IS_BINARY");
    assert.equal(values.Frame.default_variable, "WS_FRAME_DATA");
  }
  if (action.name === "CurlPro_WebsocketSend") {
    assert.equal(values.Encoding.value_string, "text");
    assert.equal(values.WsSendFailOnError.checked, false);
  }
  if (action.name === "CurlPro_SaveCookies") assert.equal(values.ParseAsJson.checked, true);
  if (values.Profile) {
    assert.ok(values.Profile.variants.includes("random"));
    assert.ok(values.Profile.variants.length >= 416);
    assert.ok(values.Profile.variants.includes(values.Profile.value_string));
  }

  let script;
  const inputs = {Url: "http://localhost/test", Body: "Текст '\"\\\n", Name: "X-Test"};
  if (values.Origin) inputs.Name = "curlpro_pref_theme";
  const editor = {
    _, $, tr, action, DisableIfAdd: false, loader: {GetAdditionalData: () => ""},
    $el: {find: id => ({val: () => {
      if (id === "#BrowserPreset") return inputs.BrowserPreset;
      const field = values[id.slice(1)];
      if (field.visible_if_checked && !values[field.visible_if_checked].checked) return "";
      return field.default_variable;
    }})},
    Invalid: msg => assert.fail(msg),
    GetInputConstructorValue: id => {
      assert.notEqual(id, "BrowserPreset", "Raw profile passed through the expression processor");
      if (values.UseBrowserPreset?.checked) assert.notEqual(id, "Profile", "Resolved hidden profile");
      if (values.CustomPresetEnabled && !values.CustomPresetEnabled.checked)
        assert.notEqual(id, "CustomPreset", "Resolved disabled custom settings");
      if (action.name === "CurlPro_Tune" && !inputs.Selection)
        assert(!["BaseAddress", "PerSecond", "Profile", "Proxy", "Device", "Timeout"].includes(id),
          "Resolved unselected option " + id);
      if (values.AllCookies)
        assert(!(values.AllCookies.checked ? ["Origin","Name"] : ["CookieDomain","CookieMode"]).includes(id));
      if (inputs.Profile === "random" && values.UsePreset) assert(!["Device", "Devices"].includes(id));
      if (values.WaitAsync?.checked) {
        assert(!["Method", "Url", "Body", "Headers", "FormFields", "FormBuilder", "FilePath", "LocalAddress", "CacheMode"].includes(id),
          "Resolved request input while waiting: " + id);
      }
      if (values.CacheEnabled && !values.CacheEnabled.checked) assert(!["CacheDir","CacheMiB"].includes(id));
      if (values.InheritLimits?.checked) assert(!["ConnectTimeout", "ResponseTimeout", "IdleTimeout", "TotalTimeout", "RedirectLimit"].includes(id));
      const value = inputs[id] || values[id].value_string || String(values[id].value_number ?? "");
      return {original: value, updated: JSON.stringify(value)};
    },
    Normalize: x => x, BrowserAutomationStudio_SaveControls: () => "",
    BrowserAutomationStudio_Append: (_, text) => { script = text; },
  };
  const select = "(function(){\n" + read(action.select) + "\n}).call(this)";
  if (values.CheckMatch) {
    values.CheckMatch.checked = true;
    assert.equal(values.CheckResponseBody.checked, false);
    assert.equal(values.NotContainsCode.checked, true);
    assert.equal(values.NotContainsHeadersText.checked, true);
    assert.equal(values.NotContainsBodyText.checked, true);
    assert.equal(values.RetryDelay.value_number, 500);
    assert.throws(() => vm.runInNewContext(select, editor), /Choose a response check/);
    values.CheckResponseBody.checked = true;
    assert.throws(() => vm.runInNewContext(select, editor), /Enter the expected text/);
    assert.equal(script, undefined);
    values.CheckMatch.checked = false;
  }
  vm.runInNewContext(select, editor);
  assert.ok(script);
  assert.ok(!script.includes("<%"));
  const invoke = asyncCall => (lib, fn, json) => {
    assert.equal(lib, dll.name);
    assert.equal(dll.exportlist.find(x => x.name === fn).isasync, asyncCall);
    const input = JSON.parse(json);
    if (values.UseBrowserPreset) {
      if (inputs.expectFundata) {
        // Every TLS parameter and dynamic token must reach the native core.
        assert.deepEqual(JSON.parse(input.browserpreset), fundata);
      } else assert.equal(input.browserpreset, values.UseBrowserPreset.checked ? inputs.BrowserPreset : "");
      if (values.UseBrowserPreset.checked) assert.equal(input.profile, "");
    }
    if (["request","updates","wsopen"].includes(input.op) && !input.waitasync)
      assert.equal(input.panel, Boolean(runtime.ScriptWorker?.GetIsRecord()));
    if (inputs.Profile === "random") assert.equal(input.profile, "random");
    assert(!Object.keys(input).some(k => k.endsWith("windowheight")));
    if (input.op === "getheader") assert.equal(input.headerid, "-1");
    if (input.op === "client" && values.Index) assert.equal(input.index, "0");
    if (input.op === "wssend") assert.equal(input.encoding, "utf8");
    if (input.op === "configure") {
      assert.equal(input.timeout, 30);
      assert.equal(input.redirects, true);
    }
    if (input.op === "settings") {
      assert.equal(input.cacheenabled, false);
      assert.equal(input.sessionprotocol, "auto");
      assert.equal(input.cookies, true);
      assert.equal(input.expectcontinuetimeout, 0);
      assert.equal(input.cachemib, 0);
      assert.equal(input.responsetimeout, 0);
      assert.equal(input.insecureskipverify, false);
      assert.equal(input.saveoutputs, undefined);
    }
    if (input.op === "request" && input.waitasync) {
      assert.equal(input.url, undefined);
      assert.equal(input.body, undefined);
      assert.equal(input.headers, undefined);
      assert.equal(input.charset, "auto");
    } else if (input.op === "request") {
      assert.equal(input.url, inputs.Url);
      assert.equal(input.connecttimeout, 5);
      assert.equal(input.responsetimeout, 60);
      assert.equal(input.match, "");
      assert.equal(input.rollback, true);
      assert.equal(input.useproxy, true);
      assert.equal(input.useheaders, true);
      assert.equal(input.usecookies, true);
      assert.equal(input.follow, true);
      if (action.name === "CurlPro_Post") assert.equal(input.contenttype, "application/x-www-form-urlencoded");
      if (values.Body) assert.equal(input.body, inputs.Body);
    }
    if (input.op === "frombrowser") {
      if (values.AllCookies.checked) {
        assert.equal(input.allcookies,true);
        assert.equal(input.cookiemode,"merge");
        assert.equal(JSON.parse(input.page).cookies[0].httpOnly,true);
      } else {
        const pref = JSON.parse(input.page);
        assert.equal(pref.value, "blue");
        assert.equal(pref.name, inputs.Name);
      }
    }
    return JSON.stringify({ok:true, origin:"https://example.com",preference:"curlpro_pref_theme=green; Path=/"});
  };
  let pageResult;
  const page = {location:{origin:"https://example.com"},document:{cookie:"curlpro_pref_theme=blue"}};
  const runtime = {
    _if: (condition, fn) => {if (condition) fn();},
    _call_function: (fn, data) => fn(data),
    _result_function: () => undefined,
    log: () => {},
    page: () => ({script: code => { pageResult = vm.runInNewContext(code, page); }}),
    save_cookies: domain => {
      assert.equal(domain,"");
      pageResult=JSON.stringify({cookies:[{name:"session_id",value:"test-only",domain:"localhost",httpOnly:true}]});
    },
    native_async: invoke(true), native: invoke(false),
    _result: () => pageResult || '{"ok":true,"body":"Тест","status":201}',
    fail: msg => assert.fail(msg),
  };
  // BAS adds ! to suspend an async call. The test callback replies synchronously.
  const source = script.replace(/\)!\s*\n/g, ");\n");
  vm.runInNewContext(source, runtime);
  if (values.UseBrowserPreset) {
    assert.equal(values.UseBrowserPreset.checked, false);
    assert.equal(values.BrowserPreset.disable_expression, true);
    assert.match(form, /go run \.\/cmd\/curlpro capture -name chrome-local/);
    values.UseBrowserPreset.checked = true;
    for (const value of ["", "[]", "{", "{}", '{"based_on":"unknown"}', '{"based_on":"chrome-158-windows","name":"random"}']) {
      inputs.BrowserPreset = value;
      assert.throws(() => vm.runInNewContext(select, editor), assert.AssertionError);
    }
    const report = {http_version:"h2",tls:{cipher_suite_ids:[]},http2:{sent_frames:[]}};
    for (const value of [report, {profile:report}]) {
      inputs.BrowserPreset = JSON.stringify(value);
      assert.throws(() => vm.runInNewContext(select, editor), /connection report/);
    }
    for (const patch of [
      {httpversion:"3"}, {http2_settings:"1:10;01:20"}, {http2_settings:"4:2147483648"},
      {http2_settings:"5:12"}, {http2_pseudo_headers_order:"maap"}, {http2_stream_weight:257},
      {http2_window_update:0}, {split_cookies:"false"}, {based_on:"chrome-159-windows"},
      {client_hints:["Authorization: private"]}, {client_hints:["dpr: #random-foo#suffix"]},
      {ciphers:""}, {ssl_version:"1.3",ssl_version_max:"1.2"}, {tls_grease:"false"},
      {client_hints:["DPR: #random-memory#"]}, {tls_key_shares_limit:0},
      ...["Cookie: private","X-Token: private","Accept: text/html","DNT: 1\r\nbad", "__proto__: 1"]
        .map(h => ({http_headers:[...fundata.http_headers, h]}))
    ]) {
      inputs.BrowserPreset = JSON.stringify({...fundata, ...patch});
      assert.throws(() => vm.runInNewContext(select, editor), assert.AssertionError);
    }
    inputs.BrowserPreset = '{"httpversion":"3",' + JSON.stringify(fundata).slice(1);
    assert.throws(() => vm.runInNewContext(select, editor), /Fundata/);
    inputs.expectFundata = true;
    const raw = JSON.stringify(fundata);
    const tree = raw.replace('["DPR:', '[0: "DPR:').replace(',"sec-ch-ua-model:', ',1: "sec-ch-ua-model:');
    const saved = '<div id="presetOutput" data-raw="' + raw.replaceAll('"', "&quot;") + '"></div>';
    for (const text of [raw, tree, saved]) {
      inputs.BrowserPreset = text;
      vm.runInNewContext(select, editor);
      vm.runInNewContext(script.replace(/\)!\s*\n/g, ");\n"), runtime);
    }
    for (const bad of [tree.replace("0: ", "9: "), saved + saved, '<div data-raw="{}"></div>']) {
      inputs.BrowserPreset = bad;
      assert.throws(() => vm.runInNewContext(select, editor), assert.AssertionError);
    }
    delete inputs.expectFundata;
    inputs.BrowserPreset = '{"profile":{"name":"Тест","based_on":"chrome-158-windows"},"notes":["[[LITERAL]] {{LITERAL}} </script> 𐐷"]}';
    vm.runInNewContext(select, editor);
    assert(!script.includes("[[LITERAL]]"));
    vm.runInNewContext(script.replace(/\)!\s*\n/g, ");\n"), runtime);
    values.UseBrowserPreset.checked = false;
    delete inputs.BrowserPreset;
  }
  if (values.AllCookies) {
    assert(values.AllCookies.checked);
    assert.match(source,/save_cookies\(/);
    assert.doesNotMatch(source,/document.cookie/);
    values.AllCookies.checked=false;
    vm.runInNewContext(select,editor);
    assert.doesNotMatch(script,/save_cookies\(/);
    vm.runInNewContext(script.replace(/\)!\s*\n/g,");\n"),runtime);
    values.AllCookies.checked=true;
  }
  if (values.Profile) {
    if (values.Selection) inputs.Selection = "profile";
    inputs.Profile = "random";
    vm.runInNewContext(select, editor);
    vm.runInNewContext(script.replace(/\)!\s*\n/g, ");\n"), runtime);
    delete inputs.Profile;
    delete inputs.Selection;
  }
  if (["Get","Post","Request","WebsocketOpen","CheckUpdates"].includes(action.name.slice(8))) {
    runtime.ScriptWorker = {GetIsRecord: () => true};
    vm.runInNewContext(source, runtime);
    delete runtime.ScriptWorker;
  }
  if (values.SaveOutputs) {
    assert.doesNotMatch(source, /VAR_\w+\s*=/);
    values.SaveOutputs.checked = true;
    vm.runInNewContext(select, editor);
    for (const f of Object.values(values).filter(f => f.default_variable)) {
      assert.ok(script.includes("VAR_" + f.default_variable + " ="));
    }
  }
  if (values.LogOnly) {
    values.LogOnly.checked = true;
    vm.runInNewContext(select, editor);
    assert.doesNotMatch(script, /VAR_\w+\s*=/);
    let logged = false;
    runtime.log = () => {logged = true;};
    vm.runInNewContext(script, runtime);
    assert.ok(logged);
  }
  if (action.name === "CurlPro_RestoreBrowserCookies") assert.equal(pageResult, "ok");
  if (values.Status && values.Url) {
    assert.equal(runtime.VAR_SAVED_STATUS, 201);
    assert.equal(runtime.VAR_SAVED_CONTENT, "Тест");
    assert.equal(runtime.VAR_SAVED_HEADERS, undefined);
    runtime._result = () => '{"ok":false,"error":"timeout"}';
    vm.runInNewContext(source, runtime);
    assert.equal(runtime.VAR_SAVED_STATUS, 0);
    assert.equal(runtime.VAR_SAVED_CONTENT, "");
    assert.equal(runtime.VAR_CURLPRO_ERROR, "timeout");
    values.InheritLimits.checked = true;
    values.SaveDetails.checked = false;
    vm.runInNewContext(select, editor);
    assert.doesNotMatch(script, /VAR_CURLPRO_(ERROR|PROTO|FINALURL)\s*=/);
    values.InheritLimits.checked = false;
    values.SaveDetails.checked = true;
    values.WaitAsync.checked = true;
    values.ThreadList.default_variable = "PENDING_IDS";
    values.ResultThreadId.default_variable = "DONE_ID";
    values.CheckMatch.checked = true;
    values.CheckResponseBody.checked = false;
    vm.runInNewContext(select, editor);
    runtime._result = () => '{"ok":true,"job":17,"jobs":[22]}';
    vm.runInNewContext(script.replace(/\)!\s*\n/g, ");\n"), runtime);
    assert.equal(runtime.VAR_DONE_ID, 17);
    assert.equal(runtime.VAR_PENDING_IDS[0], 22);
    values.CheckMatch.checked = false;
    values.WaitAsync.checked = false;
    values.ExecuteCallback.checked = true;
    inputs.Code = "response.body = response.body.toUpperCase()";
    inputs.BeforeRequestFunctionName = "Before";
    inputs.AfterRequestFunctionName = "After";
    inputs.RequestFunctionName = "OnError";
    const calls = [];
    runtime.Before = data => calls.push(data.method);
    runtime.After = data => calls.push(data.status);
    runtime.OnError = data => calls.push(data.error);
    vm.runInNewContext(select, editor);
    const hooks = script.replace(/\)!\s*\n/g, ");\n");
    runtime._result = () => '{"ok":true,"body":"example","status":200}';
    vm.runInNewContext(hooks, runtime);
    assert.equal(runtime.VAR_SAVED_CONTENT, "EXAMPLE");
    runtime._result = () => '{"ok":false,"error":"test","body":""}';
    vm.runInNewContext(hooks, runtime);
    assert.deepEqual(calls, [values.Method.value_string, 200, values.Method.value_string, "test"]);
      // FastExecuteScript runs the continuation in a new scope. The next
      // synchronous action may shadow the temporary result after _if.
      values.Fail.checked = true;
      vm.runInNewContext(select, editor);
      const resume = script.replace(/\)!\s*\n/g, ");\n");
      runtime._if = (condition, fn) => {
        if (condition) fn();
        runtime._cpResult = undefined;
      };
      runtime._result = () => '{"ok":true,"body":"example","status":200}';
      vm.runInNewContext(resume, runtime);
      runtime._result = () => '{"ok":false,"error":"expected request error","body":""}';
      assert.throws(() => vm.runInNewContext(resume, runtime), /expected request error/);
  }
  console.log("OK", action.name);
}
