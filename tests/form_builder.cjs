// Simulate the native BAS constructors and their input/change events. No DOM
// package, browser, clipboard or project data is needed in the Windows CI job.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const script = fs.readFileSync(path.join(__dirname, "../scripts/form_builder.js"), "utf8");

class Node {
  constructor(tag, parent, attrs = {}) {
    this.tag = tag;
    this.attrs = attrs;
    this.children = [];
    this.style = {};
    this.handlers = {};
    this.value = "";
    this.hidden = false;
    if (parent) parent.appendChild(this);
  }
  get firstChild() { return this.children[0]; }
  appendChild(node) {
    if (node.parent) {
      const old = node.parent.children;
      old.splice(old.indexOf(node), 1);
    }
    node.parent = this;
    this.children.push(node);
  }
  set textContent(text) {
    this.text = text;
    this.children = [];
    this.observer?.();
  }
  get textContent() { return this.text || ""; }
  setAttribute(key, value) { this.attrs[key] = value; }
  all() { return this.children.flatMap(n => [n, ...n.all()]); }
  querySelector(sel) {
    if (sel.startsWith("#")) return this.all().find(n => n.attrs.id === sel.slice(1));
    const [, attr, value] = sel.match(/^\[([a-z-]+)(?:="([^"]*)")?\]$/);
    return this.all().find(n => attr in n.attrs && (value === undefined || n.attrs[attr] === value));
  }
  get(role, index = 0) { return this.all().filter(n => n.attrs["data-cp-field"] === role)[index]; }
  visible() { return !this.hidden && (!this.parent || this.parent.visible()); }
  focus() {}
  click() {
    assert(this.visible() && !this.disabled);
    this.onclick();
  }
  fill(value) {
    assert(this.visible() && !this.disabled);
    this.value = value;
    (this.oninput || this.onchange)();
  }
  val(value) {
    if (!arguments.length) return this.value;
    this.value = value;
    return this;
  }
  on(events, fn) {
    for (const event of events.split(" ")) (this.handlers[event] ??= []).push(fn);
    return this;
  }
  trigger(event) {
    for (const fn of this.handlers[event] || []) fn.call(this);
    return this;
  }
}

function open(values = {}, action = "Post") {
  const root = new Node("div");
  const controls = {}, selectors = {};
  for (const [mode, id] of Object.entries({raw: "Body", pairs: "FormFields", advanced: "FormBuilder", type: "ContentType", mode: "BodyMode"})) {
    const parent = new Node("span", root, {"data-visible-if-checked": "CpBody" + mode});
    controls[id] = new Node("textarea", parent, {id});
    controls[id].value = values[id] ?? ({BodyMode: "raw", ContentType: "application/x-www-form-urlencoded"}[id] || "");
    selectors[id] = new Node("span", parent, {"data-selector-id": id});
    selectors[id].textContent = values[id + "Mode"] ?? "string";
  }
  const env = {
    document: {
      getElementById: name => name === "CpForm" + action ? root : null,
      createElement: tag => new Node(tag),
    },
    window: {
      setTimeout: fn => fn(),
      get localStorage() { assert.fail("builder accessed defaults"); },
    },
    MutationObserver: class {
      constructor(fn) { this.fn = fn; }
      observe(el) { el.observer = this.fn; }
    },
    $: node => node,
  };
  const install = vm.runInNewContext(script, env);
  const config = new Proxy({name: action}, {get: (obj, k) => obj[k] || k});
  install(config);
  install(config);
  const panels = root.all().filter(n => n.attrs["data-cp-builder"]);
  assert.equal(panels.length, 2, "one view per mode");
  return {
    ...controls, selectors, pairs: panels[0], advanced: panels[1],
    mode: value => controls.BodyMode.val(value).trigger("change"),
    save() {
      const result = {};
      for (const [id, control] of Object.entries(controls)) {
        result[id] = control.value;
        result[id + "Mode"] = selectors[id].textContent;
      }
      assert.equal(root.all().filter(n => n.attrs.id).length, Object.keys(controls).length);
      assert(!root.all().some(n => n.type === "file" || n.name));
      return result;
    },
  };
}

const start = open({Body: "[[RAW]]", FormFields: "name=first\nname=one=two\nflag="});
assert(!start.pairs.visible() && !start.advanced.visible());
assert(!start.FormBuilder.visible() && !start.FormFields.visible());
start.mode("pairs");
const pairs = start.pairs;
assert(pairs.visible() && !start.FormFields.visible());
assert.equal(pairs.get("value", 1).value, "one=two");
pairs.get("value", 1).fill("[[QUERY]]");
pairs.get("remove", 2).click();
pairs.get("add").click();
pairs.get("name", 2).fill("tag");
pairs.get("value", 2).fill(" a & b ");
assert.equal(start.FormFields.value, "name=first\nname=[[QUERY]]\ntag= a & b ");
pairs.get("name", 2).fill("bad=key");
assert.equal(pairs.get("name", 2).value, "tag");
pairs.get("toggle").click();
assert(start.FormFields.visible());
start.FormFields.val("a=1\nb=2").trigger("input");
pairs.get("toggle").click();
assert.equal(pairs.get("name", 1).value, "b");
assert.equal(start.Body.value, "[[RAW]]");
const edit = open(start.save());
assert.equal(edit.pairs.get("value", 1).value, "2");
edit.mode("advanced");
assert(!edit.pairs.visible() && edit.advanced.visible());
assert(!edit.FormFields.visible() && !edit.FormBuilder.visible());
const grid = edit.advanced;
grid.get("add").click();
grid.get("name").fill("label");
grid.get("value").fill('a "quote"\n<text>');
grid.get("addFile").click();
assert.equal(edit.ContentType.value, "multipart/form-data");
grid.get("name", 1).fill("upload");
grid.get("filename").fill("[[FILENAME]]");
grid.get("mime").fill("image/png");
grid.get("base64").fill("[[DATA]]");
const expected = [{name: "label", value: 'a "quote"\n<text>'},
  {name: "upload", filename: "[[FILENAME]]", contentType: "image/png", base64: "[[DATA]]"}];
assert.deepEqual(JSON.parse(edit.FormBuilder.value), expected);
grid.get("kind", 1).fill("text");
assert.equal(grid.get("value", 1).value, "[[DATA]]");
grid.get("kind", 1).fill("file");
assert.deepEqual(JSON.parse(edit.FormBuilder.value), expected);
grid.get("mime").fill("custom");
grid.get("contentType").fill("application/x-test");
const reopened = open(edit.save(), "Request");
assert.equal(reopened.advanced.get("contentType").value, "application/x-test");
assert.equal(reopened.advanced.get("base64").value, "[[DATA]]");
assert.equal(reopened.advanced.get("filename").value, "[[FILENAME]]");
reopened.advanced.get("remove", 0).click();
assert.equal(JSON.parse(reopened.FormBuilder.value).length, 1);
reopened.mode("pairs");
assert.equal(reopened.pairs.get("value").value, "1");
reopened.mode("raw");
assert.equal(reopened.Body.value, "[[RAW]]");

for (const source of ["[[JSON]]", '{"n":1234567890123456789}', '{"nested":{"foo":true}}',
                      '{"key":"one","key":"two"}', '[{"name":"a","value":"1","value":"2"}]',
                      '[{"name":"a","value":"x","unknown":1}]', "[malformed"]) {
  const f = open({BodyMode:"advanced", FormBuilder:source});
  assert(f.FormBuilder.visible() && !f.advanced.get("grid").visible());
  assert.equal(f.save().FormBuilder, source);
  f.FormBuilder.val('[{"name":"x","value":"text"}]').trigger("change");
  f.advanced.get("toggle").click();
  assert.equal(f.advanced.get("value").value, "text");
}
const obj = open({BodyMode:"advanced", FormBuilder:'{"key":"a","__proto__":"text"}'});
assert(!obj.advanced.get("addFile").visible());
obj.advanced.get("value").fill("b");
obj.advanced.get("name").fill("__proto__");
assert.equal(obj.FormBuilder.value, '{"key":"b","__proto__":"text"}');

const dynamic = open({BodyMode:"advanced", FormBuilder:"[[FIELDS]]", FormBuilderMode:"expression",
                      ContentType:"[[TYPE]]", ContentTypeMode:"expression"});
assert(dynamic.FormBuilder.visible() && !dynamic.advanced.get("grid").visible());
assert.equal(dynamic.save().FormBuilder, "[[FIELDS]]");
dynamic.FormBuilder.val("[]");
dynamic.selectors.FormBuilder.textContent = "string";
dynamic.advanced.get("addFile").click();
assert.equal(dynamic.ContentType.value, "[[TYPE]]");
assert.equal(dynamic.advanced.get("hint").textContent, "multipart");
dynamic.selectors.FormBuilder.textContent = "expression";
assert(dynamic.FormBuilder.visible() && !dynamic.advanced.get("add").visible());
console.log("POST tables passed: editing, source, expressions, multipart, disabled modes and reopening.");
