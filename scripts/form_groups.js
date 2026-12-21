// The switches filter BAS's own dropdown and write its Action field. They never
// store or copy key material, the request body or any other argument.
(function (name) {
    function category(value) {
        if (/^(sha|hmac-)/.test(value)) return "digest";
        if (/^(aes|x?chacha20)-/.test(value)) return "symmetric";
        if (/^(rsa|ed25519)-/.test(value)) return "asymmetric";
        if (/^(hkdf-|pbkdf2-|scrypt$)/.test(value)) return "kdf";
        return "utilities";
    }
    function mode(value) {
        var match = /-(encrypt|decrypt|sign|verify|generate)$/.exec(value);
        return match ? match[1] : "";
    }

    // Unknown operations, including BAS expressions, need the complete native form.
    function argumentsFor(value, group, task, legacyEncoding) {
        if (!group) return null;
        var fields = ["Action", "Result", "OutputEncoding"];
        var payload = ["Body", "InputEncoding"], key = ["Key", "KeyEncoding"];
        if (group === "digest") {
            if (/^hmac-/.test(value)) fields = fields.concat(key);
            if (/^shake/.test(value)) fields.push("DigestLength");
            return fields.concat(payload);
        }
        if (group === "symmetric") return fields.concat(payload, key, ["Info", "InfoEncoding"]);
        if (group === "asymmetric") {
            var rsa = /^rsa-/.test(value);
            if (task === "generate") {
                fields = ["Action", "PublicKey", "PrivateKey"];
                return rsa ? fields.concat(["KeyLength", "KeyFormat"]) : fields;
            }
            if (task === "sign" || task === "verify") {
                fields = ["Action", "Result", "SignatureEncoding"];
                if (legacyEncoding) fields.push("OutputEncoding");
                if (task === "verify") fields.push("Signature");
            }
            if (rsa) fields.push("HashAlgorithm");
            return fields.concat(payload, key);
        }
        if (group === "kdf") {
            fields = fields.concat(key, ["Salt", "SaltEncoding", "KeyLength"]);
            if (/^hkdf-/.test(value)) fields.push("Info", "InfoEncoding");
            if (/^pbkdf2-/.test(value)) fields.push("Iterations");
            if (value === "scrypt") fields.push("ScryptN", "ScryptR", "ScryptP", "ScryptMaxMemory");
            return fields;
        }
        switch (value) {
        case "uuid-v3": case "uuid-v5": return ["Action", "UUIDNamespace", "Result"].concat(payload);
        case "uuid-v4": return ["Action", "Result"];
        case "random-int": return ["Action", "RandomMin", "RandomMax", "Result"];
        case "random-32": return fields;
        case "random-bytes": return fields.concat(["RandomSize"]);
        case "random-string": return fields.concat(["RandomSize", "Alphabet"]);
        case "base64-encode": case "base64-decode": case "convert": return fields.concat(payload);
        default: return null;
        }
    }

    window.setTimeout(function () {
        var root = $("#CpForm" + name);
        if (!root.length || root.data("cpGroups")) return;
        root.data("cpGroups", true);

        var action = root.find("#Action"), buttons = root.find("[data-cp-operation]");
        var variants = root.find('a.variant[data-result="Action"][data-variant]');
        var modes = root.find("[data-cp-mode]"), hmac = root.find("[data-cp-hmac]");
        var fields = root.find("[data-cp-field]"), notes = root.find("[data-cp-note]");
        var signature = root.find("#SignatureEncoding"), output = root.find("#OutputEncoding");
        var groups = Object.create(null), last = Object.create(null), options = [];
        variants.each(function () {
            var value = this.getAttribute("data-variant");
            var group = category(value);
            groups[value] = group;
            options.push(value);
            if (!last[group]) last[group] = value;
        });

        function literal() {
            return root.find('[data-selector-id="Action"]').text().trim() === "string";
        }
        function change(value) {
            if (literal() && groups[value]) action.val(value).trigger("change");
        }
        function display(group, value) {
            // Include the legacy output encoding for 1.2 signature actions whose
            // signature format still falls back to this non-default setting.
            var task = mode(value), keyed = /^hmac-/.test(value);
            var legacy = !signature.length || (signature.val() === "auto" &&
                output.length && output.val() !== "auto");
            var visible = argumentsFor(value, groups[value], task, legacy);
            var help = {
                private: group === "asymmetric" && (task === "sign" || task === "decrypt"),
                public: group === "asymmetric" && (task === "verify" || task === "encrypt"),
                secret: group === "kdf" && !!value,
                uuid: value === "uuid-v3" || value === "uuid-v5",
                decrypt: task === "decrypt"
            };
            fields.each(function () {
                this.hidden = !!visible && visible.indexOf(this.getAttribute("data-cp-field")) < 0;
            });
            notes.each(function () {
                this.hidden = !help[this.getAttribute("data-cp-note")];
            });
            hmac.each(function () {
                this.checked = keyed;
                this.parentNode.hidden = group !== "digest" || !(keyed || groups["hmac-" + value]);
            });
            modes.each(function () {
                var wanted = this.getAttribute("data-cp-mode");
                this.checked = wanted === task;
                this.parentNode.hidden = !task || !options.some(function (item) {
                    return groups[item] === group && mode(item) === wanted;
                });
            });
            variants.each(function () {
                var item = this.getAttribute("data-variant");
                var show = !group || groups[item] === group;
                if (task) show = show && mode(item) === task;
                if (group === "digest" && value) show = show && /^hmac-/.test(item) === keyed;
                $(this).closest("li").toggle(show);
            });
            buttons.each(function () {
                var id = this.getAttribute("data-cp-operation"), active = group === id;
                this.disabled = !last[id];
                this.setAttribute("aria-pressed", String(active));
                $(this).toggleClass("active", active);
            });
        }
        function reflect() {
            var value = literal() && groups[action.val()] ? action.val() : "";
            var group = groups[value];
            if (group) last[group] = value;
            display(group, value);
        }
        buttons.on("click", function () {
            var group = this.getAttribute("data-cp-operation");
            if (literal() && (!action.val() || groups[action.val()])) change(last[group]);
            else display(group, "");
        });
        modes.on("change", function () {
            if (!this.checked) return;
            var current = action.val(), wanted = this.getAttribute("data-cp-mode");
            var exact = current.replace(/-[^-]+$/, "-" + wanted);
            var family = current.split("-")[0], best = "", fallback = "";
            options.forEach(function (item) {
                if (groups[item] !== groups[current] || mode(item) !== wanted) return;
                if (!fallback) fallback = item;
                if (!best && item.split("-")[0] === family) best = item;
            });
            change(groups[exact] ? exact : best || fallback);
        });
        hmac.on("change", function () {
            var hash = action.val().replace(/^hmac-/, "");
            change(this.checked ? "hmac-" + hash : hash);
        });
        action.on("input change", reflect);
        signature.on("change", reflect);
        output.on("change", reflect);
        reflect();
    }, 0);
})
