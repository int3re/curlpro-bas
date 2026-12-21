// Check contextual fields independently of the BAS installation. Model only the
// native selectors used by the interface. Operation values always live in Action.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

function element(value) {
  return {
    value, length: 1, parentNode: {}, events: {},
    on(names, fn) { for (const name of names.split(" ")) this.events[name] = fn; },
    trigger(name) { this.events[name].call(this); },
    val(v) { if (!arguments.length) return this.value; this.value = v; return this; },
    text() { return this.value; },
    getAttribute() { return this.value; },
    setAttribute(name, val) { this[name] = val; },
    closest(sel) { assert.equal(sel, "li"); return this; },
    toggle(visible) { this.visible = visible; },
    toggleClass(name, on) { this[name] = on; },
  };
}

function controls(ids) {
  const values = ids.split(/\s+/).filter(Boolean).map(element);
  return {
    values,
    each(fn) { values.forEach(item => fn.call(item)); },
    on(events, fn) { values.forEach(item => item.on(events, fn)); },
    get(id) { return values.find(item => item.value === id); },
  };
}

const action = element("rsa-pkcs1-verify"), type = element("string");
const signature = element("auto"), output = element("auto");
const tabs = controls("digest symmetric asymmetric kdf utilities");
const modes = controls("encrypt decrypt sign verify generate");
const mac = controls("Hmac"), hmac = mac.get("Hmac");
const options = controls(
  "sha256 hmac-sha256 sha512-256 hmac-sha512-256 shake128 shake256 " +
  "aes-gcm-encrypt aes-gcm-decrypt chacha20-poly1305-encrypt chacha20-poly1305-decrypt " +
  "xchacha20-poly1305-encrypt xchacha20-poly1305-decrypt " +
  "rsa-oaep-encrypt rsa-oaep-decrypt rsa-pss-sign rsa-pss-verify rsa-pkcs1-sign rsa-pkcs1-verify " +
  "rsa-generate ed25519-sign ed25519-verify ed25519-generate " +
  "hkdf-sha256 pbkdf2-sha512 scrypt base64-encode base64-decode random-32 random-bytes " +
  "random-string random-int uuid-v3 uuid-v4 uuid-v5 convert"
);
const fields = controls(
  "Action Body InputEncoding OutputEncoding Result DigestLength Key KeyEncoding Signature " +
  "SignatureEncoding HashAlgorithm KeyLength KeyFormat PublicKey PrivateKey Salt SaltEncoding Info " +
  "InfoEncoding Iterations ScryptN ScryptR ScryptP ScryptMaxMemory RandomSize RandomMin RandomMax " +
  "Alphabet UUIDNamespace"
);
const notes = controls("private public secret uuid decrypt");
const selectors = {
  "#Action": action, "#SignatureEncoding": signature, "#OutputEncoding": output,
  '[data-selector-id="Action"]': type, "[data-cp-operation]": tabs,
  'a.variant[data-result="Action"][data-variant]': options,
  "[data-cp-mode]": modes, "[data-cp-hmac]": mac, "[data-cp-field]": fields, "[data-cp-note]": notes,
};
const root = {
  length: 1,
  data(k, v) { if (arguments.length === 2) this[k] = v; return this[k]; },
  find(k) { assert.ok(selectors[k], k); return selectors[k]; },
};
const env = {
  window: {setTimeout: fn => fn()},
  $(arg) { if (arg === "#CpFormCrypt") return root; return arg; },
};
const script = path.join(__dirname, "../scripts/form_groups.js");
vm.runInNewContext(fs.readFileSync(script, "utf8"), env, {filename: script})("Crypt");

function visible(expected) {
  const shown = fields.values.filter(f => !f.hidden).map(f => f.value).sort();
  assert.deepEqual(shown, ("Action " + expected).split(" ").sort(), action.value);
}
function pick(value) {
  action.val(value).trigger("change");
  assert(options.get(value).visible, value);
}
function switchMode(name, value) {
  const mode = modes.get(name);
  assert(!mode.parentNode.hidden, name);
  mode.checked = true;
  mode.trigger("change");
  assert.equal(action.value, value);
  assert.equal(modes.values.filter(el => el.checked).length, 1);
}

// Reopening an existing action must preserve its padding, algorithm and outputs.
assert.equal(action.value, "rsa-pkcs1-verify");
assert(tabs.get("asymmetric").active && modes.get("verify").checked);
assert(!notes.get("public").hidden);
visible("Body InputEncoding Key KeyEncoding HashAlgorithm Signature SignatureEncoding Result");
output.val("hex").trigger("change");
assert(!fields.get("OutputEncoding").hidden);
signature.val("base64").trigger("change");
assert(fields.get("OutputEncoding").hidden);
switchMode("sign", "rsa-pkcs1-sign");
assert(!notes.get("private").hidden);
visible("Body InputEncoding Key KeyEncoding HashAlgorithm SignatureEncoding Result");
switchMode("generate", "rsa-generate");
visible("KeyLength KeyFormat PublicKey PrivateKey");
pick("ed25519-generate");
visible("PublicKey PrivateKey");
switchMode("sign", "ed25519-sign");
switchMode("verify", "ed25519-verify");
visible("Body InputEncoding Key KeyEncoding Signature SignatureEncoding Result");
switchMode("encrypt", "rsa-oaep-encrypt");
switchMode("decrypt", "rsa-oaep-decrypt");
visible("Body InputEncoding Key KeyEncoding HashAlgorithm OutputEncoding Result");

tabs.get("symmetric").trigger("click");
pick("xchacha20-poly1305-encrypt");
assert(modes.get("verify").parentNode.hidden);
assert(!options.get("rsa-oaep-encrypt").visible);
switchMode("decrypt", "xchacha20-poly1305-decrypt");
visible("Body InputEncoding Key KeyEncoding Info InfoEncoding OutputEncoding Result");
tabs.get("asymmetric").trigger("click");
assert.equal(action.value, "rsa-oaep-decrypt");
tabs.get("digest").trigger("click");
assert(!hmac.parentNode.hidden);
visible("Body InputEncoding OutputEncoding Result");
hmac.checked = true;
hmac.trigger("change");
assert.equal(action.value, "hmac-sha256");
assert(!options.get("sha256").visible);
visible("Body InputEncoding Key KeyEncoding OutputEncoding Result");
pick("hmac-sha512-256");
hmac.checked = false;
hmac.trigger("change");
assert.equal(action.value, "sha512-256");
pick("shake128");
assert(hmac.parentNode.hidden);
visible("Body InputEncoding DigestLength OutputEncoding Result");

pick("hkdf-sha256");
visible("Key KeyEncoding Salt SaltEncoding Info InfoEncoding KeyLength OutputEncoding Result");
pick("pbkdf2-sha512");
visible("Key KeyEncoding Salt SaltEncoding Iterations KeyLength OutputEncoding Result");
pick("scrypt");
visible("Key KeyEncoding Salt SaltEncoding ScryptN ScryptR ScryptP ScryptMaxMemory KeyLength OutputEncoding Result");
pick("random-int");
visible("RandomMin RandomMax Result");
pick("random-string");
visible("RandomSize Alphabet OutputEncoding Result");
pick("random-bytes");
visible("RandomSize OutputEncoding Result");
pick("random-32");
visible("OutputEncoding Result");
pick("uuid-v4");
visible("Result");
pick("uuid-v5");
visible("Body InputEncoding UUIDNamespace Result");
pick("convert");
visible("Body InputEncoding OutputEncoding Result");

// A custom value or expression has no known set of arguments at edit time.
action.val("[[OP]]").trigger("change");
tabs.get("utilities").trigger("click");
assert.equal(action.value, "[[OP]]");
assert(fields.values.every(el => !el.hidden));
type.val("expression");
action.val("sha256").trigger("change");
tabs.get("kdf").trigger("click");
assert.equal(action.value, "sha256");
assert(fields.values.every(el => !el.hidden));
console.log("Crypt forms passed for five categories, modes, HMAC, context fields and editing.");
