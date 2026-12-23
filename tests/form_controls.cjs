// Exercise toolbox scripts without opening BAS or reading the user's clipboard.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

function load(name, env, config) {
  const script = path.join(__dirname, "../scripts/form_" + name + ".js");
  const install = vm.runInNewContext(fs.readFileSync(script, "utf8"), env, {filename: script});
  install(config);
}

// Minimal jQuery-style events and controls for the same selectors the BAS templates emit.
class Control {
  constructor(value = "", checked = false) {
    this.value = this.defaultValue = value;
    this.checked = this.defaultChecked = checked;
    this.handlers = {};
    this.length = 1;
  }
  val(value) { return arguments.length ? this.prop("value", value) : this.value; }
  text() { return this.value; }
  data(...args) { return this.prop(...args); }
  prop(key, value) {
    if (arguments.length === 1) return this[key];
    this[key] = value;
    return this;
  }
  getAttribute() { return this.value; }
  setAttribute(key, value) { this[key] = value; }
  is(selector) { assert.equal(selector, ":checked"); return this.checked; }
  closest(selector) { assert.equal(selector, "li"); return this; }
  parent() { return this; }
  css(key, value) { this.style[key] = value; return this; }
  toggle(visible) { this.visible = visible; }
  toggleClass(name, on) { this[name] = on; }
  on(events, callback) {
    for (const event of events.split(" ")) (this.handlers[event] ??= []).push(callback);
    return this;
  }
  trigger(event, detail) {
    for (const fn of this.handlers[event] || []) fn.call(this, detail);
    return this;
  }
}

function collection(elements = []) {
  return {
    length: elements.length,
    each(fn) { elements.forEach((el, i) => fn.call(el, i)); },
    map(fn) { return {get: () => elements.map((el, i) => fn.call(el, i))}; },
    on(events, fn) { elements.forEach(el => el.on(events, fn)); },
  };
}

function openForm(name, storage, isedit) {
  const root = new Control(), panel = new Control(), error = new Control();
  const url = new Control(), action = new Control("sha512");
  const fields = {
    Url: url, Action: action, Http1: new Control(), Http3: new Control(),
    AsyncMode: new Control(), WaitAsync: new Control(), RetryDelay_number: new Control("0"),
    Method: new Control("GET"), BodyMode: new Control("raw"), ContentType: new Control("application/json"),
    Status: new Control("CURLPRO_STATUS"), ProxyPassword: new Control(), Headers: new Control(),
    Profile: new Control("chrome-158-windows"), ThreadList: new Control("THREAD_LIST"),
    HeadersWindowHeight: new Control(isedit ? "267" : ""),
    NotContainsBodyText: new Control("", true),
    CpNotContainsBodyTextyes: new Control("yes"), CpNotContainsBodyTextno: new Control("no"),
  };
  fields.Headers.style = {height: "100px"};
  fields.Headers[0] = fields.Headers;
  const radios = ["raw", "pairs", "advanced"].map(value =>
    fields["CpBody" + value] = new Control(value, value === "raw"));
  const save = new Control("save"), reset = new Control("reset");
  const statuses = ["save", "reset", "error"].map(v => new Control(v));
  const buttons = ["digest", "symmetric", "asymmetric", "kdf", "utilities"].map(v => new Control(v));
  const variants = {
    Profile: ["brave-1-android", "chrome-158-windows", "chrome-158-linux", "chrome-157-windows"],
    Method: ["GET", "PUT", "POST"], ContentType: ["application/json"],
    Action: ["sha256", "sha512", "hmac-sha512", "aes-gcm-encrypt", "rsa-generate",
             "ed25519-sign", "hkdf-sha256", "pbkdf2-sha512", "uuid-v4"],
  };
  for (const id in variants) variants[id] = variants[id].map(v => new Control(v));
  const selectors = {Action: new Control("string"), Method: new Control("string"), Profile: new Control("string"),
    Url: new Control("string"), BodyMode: new Control("string"), RetryDelay: new Control("int"),
    ContentType: new Control("string")};
  const jobs = new Control();
  root.find = panel.find = key => {
    if (key === "[data-cp-jobs]") return jobs;
    if (key.startsWith("#")) return fields[key.slice(1)] || collection();
    if (key.startsWith("textarea")) return collection();
    if (key === 'input[name="CpBodyMode"]') return collection(radios);
    if (key === 'input[name="CpDefaults"]') return collection([save, reset]);
    if (key === "[data-cp-paste-error]") return error;
    if (key === "[data-cp-status]") return collection(statuses);
    if (key === "[data-cp-operation]") return collection(buttons);
    if (["[data-cp-mode]", "[data-cp-hmac]", "[data-cp-field]", "[data-cp-note]"].includes(key)) return collection();
    const id = key.match(/data-(selector-id|result)="(\w+)"/);
    if (id) return id[1] === "selector-id" ? selectors[id[2]] : collection(variants[id[2]]);
    assert.fail("Unexpected selector " + key);
  };
  const env = {
    URL, _GobalModel: {attributes: {isedit}},
    ResizeObserver: class {
      constructor(notify) { this.notify = notify; }
      observe(field) { field.resize = this.notify; this.notify(); }
    },
    window: {setTimeout: fn => fn(), localStorage: storage},
    $(key) {
      if (key instanceof Control) return key;
      if (key === "#CpForm" + name) return root;
      if (key === "#CpDefaults" + name) return panel;
      assert.fail("Unexpected root " + key);
    },
  };
  const config = {name, editors: ["Headers"], checks: ["Http1", "Http3", "AsyncMode", "WaitAsync"],
    variables: ["Status"], choices: ["Method", "BodyMode", "ContentType"], numbers: {RetryDelay: 60000}};
  if (name === "Crypt") load("groups", env, name);
  else if (name === "Settings") load("profiles", env, name);
  else load("editor", env, config);
  load("preferences", env, config);
  return {root, fields, save, reset, statuses, error, selectors, buttons, variants, jobs};
}

const data = {};
const storage = {
  setItem(k, v) { data[k] = v; },
  getItem(k) { return data[k] ?? null; },
  removeItem(k) { delete data[k]; },
};
const first = openForm("Request", storage, false);
const f = first.fields;
// BAS verifies every unchanged field during an edit. Initial observer delivery,
// opening a hidden section, and focusing an untouched editor must be read-only.
assert.equal(f.HeadersWindowHeight.val(), "");
f.Headers.resize();
f.Headers.trigger("blur");
assert.equal(f.HeadersWindowHeight.val(), "");
assert.equal(first.jobs.visible, false);
assert(f.CpNotContainsBodyTextno.checked);
f.CpNotContainsBodyTextyes.prop("checked", true).trigger("change");
assert(!f.NotContainsBodyText.checked && !f.CpNotContainsBodyTextno.checked);
f.NotContainsBodyText.prop("checked", true).trigger("change");
assert(f.CpNotContainsBodyTextno.checked && !f.CpNotContainsBodyTextyes.checked);
f.Http1.prop("checked", true).trigger("change");
f.Http3.prop("checked", true).trigger("change");
assert.equal(f.Http1.checked, false);
f.WaitAsync.prop("checked", true).trigger("change");
assert.equal(first.root["cp-waiting"], true);
assert.equal(first.jobs.visible, true);
f.AsyncMode.prop("checked", true).trigger("change");
assert.equal(first.root["cp-waiting"], false);
assert.equal(first.jobs.visible, true);
assert.equal(f.WaitAsync.checked, false);
f.CpBodyraw.checked = false;
f.CpBodypairs.prop("checked", true).trigger("change");
assert.equal(f.BodyMode.val(), "pairs");
f.ContentType.val("application/json;token=SECRET");
f.ProxyPassword.val("SECRET");
f.Headers.val("SECRET");
f.Headers.style.height = "234px";
f.Headers.trigger("mouseup");
assert.equal(f.HeadersWindowHeight.val(), "234");
f.Url.val("https://example.com/SECRET");
f.Status.val("MY_STATUS");
f.Method.val("PUT");
f.RetryDelay_number.val("59");
first.save.trigger("click");
assert(!JSON.stringify(data).includes("SECRET"));

const edit = openForm("Request", storage, true).fields;
assert.equal(edit.Headers.style.height, "267px");
assert.equal(edit.HeadersWindowHeight.val(), "267");
edit.Headers.style.height = "310px";
edit.Headers.resize();
assert.equal(edit.HeadersWindowHeight.val(), "310");
assert.equal(edit.Method.val(), "GET");
assert.equal(edit.BodyMode.val(), "raw");
edit.BodyMode.val("advanced").trigger("change");
assert(edit.CpBodyadvanced.checked);

const second = openForm("Request", storage, false);
assert.equal(second.fields.Headers.style.height, "234px");
assert.equal(second.fields.HeadersWindowHeight.val(), "234");
assert.equal(second.fields.Headers.val(), "");
assert.equal(second.fields.Status.val(), "MY_STATUS");
assert.equal(second.fields.Method.val(), "PUT");
assert.equal(second.fields.RetryDelay_number.val(), "59");
assert.equal(second.fields.BodyMode.val(), "pairs");
assert(second.fields.CpBodypairs.checked);
assert.equal(openForm("Post", storage, false).fields.Method.val(), "GET");
second.reset.trigger("click");
assert.equal(second.fields.Headers.style.height, "100px");
assert.equal(second.fields.HeadersWindowHeight.val(), "");
assert.equal(second.fields.Status.val(), "CURLPRO_STATUS");
assert.equal(second.fields.BodyMode.val(), "raw");
assert.equal(second.fields.Method.val(), "GET");
assert.deepEqual(data, {});

const noStorage = openForm("Request", null, false);
const profiles = openForm("Settings", storage, false);
profiles.fields.Profile.val("Windows chrome 158").trigger("input");
assert.deepEqual(profiles.variants.Profile.map(c => c.visible), [false, true, false, false]);
profiles.fields.Profile.val("chrome-158-windows").trigger("change");
assert(profiles.variants.Profile.every(c => c.visible));
profiles.selectors.Profile.val("expression");
profiles.fields.Profile.val("[[PROFILE]]").trigger("input");
assert(profiles.variants.Profile.every(c => c.visible));
noStorage.save.trigger("click");
assert.equal(noStorage.statuses[2].hidden, false);
data["curlpro.bas.defaults.v1.Request"] = JSON.stringify({
  Method: "PUT", Url: "SECRET", Status: "{{SECRET}}", BodyMode: "bogus", RetryDelay: "60001",
});
const checked = openForm("Request", storage, false);
assert.equal(checked.fields.Url.val(), "");
assert.equal(checked.fields.Status.val(), "CURLPRO_STATUS");
assert.equal(checked.fields.BodyMode.val(), "raw");
assert.equal(checked.fields.RetryDelay_number.val(), "0");
checked.selectors.Method.val("expression");
checked.save.trigger("click");
assert(!JSON.stringify(data).includes("PUT"));
checked.reset.trigger("click");

const form = openForm("Request", storage, false);
function paste(text, originalValue = "") {
  const url = form.fields.Url.val(originalValue);
  let blocked = false;
  url.trigger("paste", {preventDefault: () => { blocked = true; }, clipboardData: {getData: () => text}});
  return {url: url.val(), method: form.fields.Method.val(), blocked, error: form.error.hidden === false};
}
for (const [raw, method, url] of [
  ["curl 'https://example.com/api/items?query=SECRET' --data 'SECRET' -H 'Authorization: SECRET'", "POST", "https://example.com/api/items"],
  ['fetch("https://example.com/test", {"method": "PUT","headers":{"Authorization":"SECRET"}});', "PUT", "https://example.com/test"],
  ["GET /sample?auth=SECRET HTTP/1.1\r\nHost: test.local\r\nCookie: SECRET\r\n\r\n", "GET", "https://test.local/sample"],
  ["curl -X GET --url https://example.com -b 'SECRET'", "GET", "https://example.com/"],
  ['curl --request="PATCH" --url="https://example.com/z" --data-raw="x=1"', "PATCH", "https://example.com/z"],
  ["curl -G --data-urlencode 'q=task' https://example.com/search", "GET", "https://example.com/search"],
  ["curl https://example.com/items -dq=12", "POST", "https://example.com/items"],
  ["curl -X POST -H 'Cookie: SECRET' 'https://example.com/json' --data-raw '{\"x\":\"SECRET\"}'", "POST", "https://example.com/json"],
]) {
  assert.deepEqual(paste(raw), {url, method, blocked: true, error: false});
  assert.equal(form.fields.Headers.val(), "");
}
for (const raw of [
  'curl "https://user:pass@example.com/"', 'curl "file:///test"', 'curl -H "x: private" https://example.com/{{VAR}}',
  'fetch(getLocation())', 'fetch("https://example.com/", {method: run()})', 'curl https://one.test/ https://two.test/',
  "GET /abc HTTP/1.1\r\nHost: user@host.local\r\n",
  "curl 'https://example.com/unclosed",
  'curl https://example.com --data="oops',
]) {
  const got = paste(raw);
  assert(!got.url && got.error && got.blocked, raw);
}
assert(!paste("https://example.com/").blocked);
for (const [command, expected] of [
  ["curl --request=PUT --url=https://example.com --json '{}'", "application/json"],
  ['curl https://example.com --json="{\\"x\\":1}"', "application/json"],
  ["curl -H'Content-Type: application/json' https://example.com -d'{}'", "application/json"],
  ["curl https://example.com -H 'Content-Type: text/plain; charset=UTF-8' -d 'test'", "text/plain"],
  ['fetch("https://example.com/", {"method":"POST","headers":{"Content-Type":"application/octet-stream"}})', "application/octet-stream"],
  ["POST /items HTTP/1.1\r\nHost: test.local\r\nContent-Type: multipart/form-data; boundary=a\r\n\r\n", "multipart/form-data"],
  ["POST /items HTTP/1.1\r\nHost: test.local\r\n\r\nContent-Type: text/plain", ""],
  ["curl https://example.com -H 'Content-Type: [[VARIABLE]]' -d 'test'", ""],
]) {
  form.fields.ContentType.val("");
  assert(!paste(command).error);
  assert.equal(form.fields.ContentType.val(), expected);
}
form.fields.ContentType.val("text/custom");
paste("curl https://example.com --json '{}'");
assert.equal(form.fields.ContentType.val(), "text/custom");
assert(!paste("curl https://example.com/", "existing").blocked);
form.selectors.Method.val("expression");
assert.equal(paste("curl https://example.com/").url, "");

const crypt = openForm("Crypt", storage, true);
const action = crypt.fields.Action;
assert.equal(action.val(), "sha512");
assert(crypt.buttons[0].active);
for (const [i, expected] of ["sha512", "aes-gcm-encrypt", "rsa-generate", "hkdf-sha256", "uuid-v4"].entries()) {
  crypt.buttons[i].trigger("click");
  assert.equal(action.val(), expected);
  assert(crypt.variants.Action.find(v => v.value === expected).visible);
}
action.val("ed25519-sign").trigger("change");
assert(crypt.buttons[2].active);
crypt.buttons[0].trigger("click");
crypt.buttons[2].trigger("click");
assert.equal(action.val(), "ed25519-sign");
action.val("[[CUSTOM]]").trigger("change");
crypt.buttons[1].trigger("click");
assert.equal(action.val(), "[[CUSTOM]]");
// The new controls must always reflect BAS's saved values on reopen.
function navigation(root, action) {
  root.parentNode = action;
  root.hasAttribute = () => false;
  root.setAttribute = () => {};
  load("navigation", {window:{setTimeout: fn=>fn()}, document:{getElementById:()=>root},
    $: node=>Array.isArray(node) ? collection(node) : node}, "Test");
}
{
  const log = new Control("", true);
  const buttons = ["var","log"].map(cpTarget => Object.assign(new Control(), {dataset:{cpTarget}}));
  const targets = {hidden:true, querySelectorAll:()=>buttons};
  navigation({querySelector:()=>log}, {querySelector:()=>targets});
  assert.equal(targets.hidden, false);
  assert.equal(buttons[1]["aria-pressed"], "true");
  buttons[0].onclick();
  assert.equal(log.checked, false);
  assert.equal(buttons[0]["aria-pressed"], "true");
  log.prop("checked",true).trigger("change");
  assert.equal(buttons[0]["aria-pressed"], "false");
}
{
  const buttons = ["Main","Async","All"].map(cpView => Object.assign(new Control(), {
    dataset:{cpView}, classList:{toggle:(key,flag)=>{if (cpView==="Async") buttons[1][key]=flag;}}
  }));
  const field = new Control("original");
  const inputs = Object.assign([field], {on:(...args)=>field.on(...args)});
  const opened = [];
  const panes = ["Main","Async"].map(cpPane => ({
    dataset:{cpPane}, querySelectorAll:s=>s.includes("preserve") ? inputs : [{click:()=>opened.push(cpPane)}]
  }));
  const nav = {hidden:true,querySelectorAll:()=>buttons,querySelector:()=>buttons[1]};
  navigation({querySelector:s=>s==="#WaitAsync"?{checked:true}:null,querySelectorAll:()=>panes},
             {querySelector:()=>nav});
  assert.equal(nav.hidden, false);
  assert.deepEqual(panes.map(p=>p.hidden),[true,false]);
  field.val("edited").trigger("input");
  assert.equal(buttons[1]["cp-changed"],true);
  buttons[0].onclick();
  assert.deepEqual(panes.map(p=>p.hidden),[false,true]);
  buttons[2].onclick();
  assert.deepEqual(panes.map(p=>p.hidden),[false,false]);
  // Only the first visit opens a secondary section. Main's optional
  // URL and JSON fields stay closed even after switching to All.
  assert.deepEqual(opened,["Async"]);
  assert.equal(field.val(),"edited");
}
{
  const numeric = Object.assign(new Control("400"), {id:"MaxElapsed_number"});
  const expression = Object.assign(new Control(""), {id:"MaxElapsed"});
  const selector = {textContent:"int"};
  const header = {classList:{contains:()=>false, toggle:(key,flag)=>{ header[key]=flag; }}};
  let clicks = 0;
  const fields = {"#CpJsonCheck":{closest:()=>header, click:()=>clicks++},
    "#MaxElapsed":expression, "#MaxElapsed_number":numeric, "#WaitAsync":new Control(),
    '[data-selector-id="MaxElapsed"]':selector};
  navigation({querySelector:s=>fields[s],querySelectorAll:()=>[]},
             {querySelector:()=>({querySelectorAll:()=>[]})});
  assert.equal(clicks,1);
  assert.equal(header["cp-configured"],true);
  numeric.val("0").trigger("input");
  assert.equal(header["cp-configured"],false);
  selector.textContent="expression";
  expression.val("[[LIMIT]]").trigger("change");
  assert.equal(header["cp-configured"],true);
  assert.equal(clicks,1);
}
for (const [section, key] of [["RequestHeaders","Headers"],["SaveFile","FilePath"]]) {
  for (const value of ["", "saved"]) {
    const header = {classList:{contains:()=>false, toggle:(k,v)=>{header[k]=v;}}};
    let clicks = 0;
    const fields = {["#Cp"+section+"Check"]:{closest:()=>header, click:()=>clicks++},
      ["#"+key]:new Control(value), "#WaitAsync":new Control()};
    navigation({querySelector:s=>fields[s],querySelectorAll:()=>[]},
               {querySelector:()=>({querySelectorAll:()=>[]})});
    assert.equal(clicks,value?1:0);
    assert.equal(header["cp-configured"],!!value);
    fields["#"+key].val("edited").trigger("input");
    assert.equal(header["cp-configured"],true);
    assert.equal(clicks,value?1:0);
  }
}
console.log("BAS form controls passed including request navigation and output destinations.");
