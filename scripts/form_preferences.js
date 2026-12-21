// Called as part of the BAS interface template. The elements appear after it returns.
(function (config) {
    var editing = typeof _GobalModel === "undefined" || !_GobalModel.attributes ||
        !!_GobalModel.attributes.isedit;
    window.setTimeout(function () {
        var root = $("#CpForm" + config.name);
        var panel = $("#CpDefaults" + config.name);
        if (!root.length || !panel.length || panel.data("cpReady")) return;
        panel.data("cpReady", true);

        function control(id) { return root.find("#" + id); }
        function exclusive(left, right) {
            control(left).on("change", function () {
                if (this.checked) control(right).prop("checked", false).trigger("change");
            });
        }
        exclusive("Http1", "Http3");
        exclusive("Http3", "Http1");
        exclusive("AsyncMode", "WaitAsync");
        exclusive("WaitAsync", "AsyncMode");
        if (control("LogOnly").length) {
            control("LogOnly").on("change", function () {
                root.find("[data-cp-destination]").toggle(!this.checked);
            }).trigger("change");
        }

        if (control("ThreadList").length) {
            if (control("InheritLimits").length) {
                control("InheritLimits").on("change", function () {
                    root.toggleClass("cp-inherit", this.checked);
                }).trigger("change");
            }
            var jobs = root.find("[data-cp-jobs]");
            function jobOutputs() {
                var waiting = control("WaitAsync").prop("checked");
                root.toggleClass("cp-waiting", !!waiting);
                jobs.toggle(control("AsyncMode").prop("checked") || waiting);
            }
            control("AsyncMode").on("change", jobOutputs);
            control("WaitAsync").on("change", jobOutputs);
            jobOutputs();
        }

        ["NotContainsCode", "NotContainsBodyText", "NotContainsHeadersText"].forEach(function (name) {
            var negative = control(name);
            if (!negative.length) return;
            var yes = control("Cp" + name + "yes"), no = control("Cp" + name + "no");
            function reflect() {
                yes.prop("checked", !negative.prop("checked"));
                no.prop("checked", negative.prop("checked"));
            }
            function change() {
                if (this.checked) negative.prop("checked", this.value === "no").trigger("change");
            }
            yes.on("change", change);
            no.on("change", change);
            negative.on("change", reflect);
            reflect();
        });

        var mode = control("BodyMode");
        if (mode.length) {
            var radios = root.find('input[name="CpBodyMode"]');
            radios.on("change", function () {
                if (this.checked && mode.val() !== this.value) mode.val(this.value).trigger("change");
            });
            mode.on("change", function () {
                var value = mode.val();
                if (["raw", "pairs", "advanced"].indexOf(value) === -1) value = "raw";
                var selected = control("CpBody" + value);
                if (!selected.is(":checked")) selected.prop("checked", true).trigger("change");
            }).trigger("change");
        }

        // Only built-in choices are reusable. Free text, BAS expressions, paths
        // and URLs must never be copied into preferences.
        var key = "curlpro.bas.defaults.v1." + config.name;
        var controls = [];
        function register(id, kind, isValid) {
            var field = control(kind === "int" ? id + "_number" : id);
            if (!field.length) return;
            controls.push({id: id, field: field, kind: kind, valid: isValid});
        }
        config.checks.forEach(function (id) {
            register(id, "check", function (v) { return typeof v === "boolean"; });
        });
        Object.keys(config.numbers).forEach(function (id) {
            register(id, "int", function (v) {
                if ((id === "HeaderId" || id === "ExpectContinueTimeout") && v === "-1") return true;
                if (id === "RandomMin" || id === "RandomMax") {
                    return typeof v === "string" && /^-?\d{1,16}$/.test(v) && Math.abs(Number(v)) <= config.numbers[id];
                }
                return typeof v === "string" && /^\d{1,10}$/.test(v) &&
                    Number(v) >= (id === "Attempts" || id === "Timeout" ? 1 : 0) && Number(v) <= config.numbers[id];
            });
        });
        config.variables.forEach(function (id) {
            // This is the output identifier only. Never resolve a BAS variable.
            register(id, "var", function (v) {
                return typeof v === "string" && /^[A-Z0-9_А-ЯЁ]{1,80}$/i.test(v);
            });
        });
        config.choices.forEach(function (id) {
            var choices = id === "BodyMode" ? ["raw", "pairs", "advanced"] : [];
            root.find('a.variant[data-result="' + id + '"][data-variant]').each(function () {
                choices.push(this.getAttribute("data-variant"));
            });
            register(id, "string", function (v) {
                return typeof v === "string" && choices.indexOf(v) >= 0;
            });
        });
        function literal(c) {
            if (c.kind === "check" || c.kind === "var") return true;
            return root.find('[data-selector-id="' + c.id + '"]').text().trim() === c.kind;
        }
        function validHeight(value) {
            return typeof value === "number" && value >= 40 && value <= 1600 && value % 1 === 0;
        }
        var editors = [];
        (config.editors || []).forEach(function (id) {
            var field = control(id), key = id + "WindowHeight", stored = control(key);
            if (!field.length || !field.prop("style")) return;
            var editor = {key: key, field: field, initial: field.prop("style").height};
            editors.push(editor);
            if (!stored.length) return;
            var height = Number(stored.val());
            if (editing && validHeight(height)) field.css("height", height + "px");
            // ResizeObserver also fires on first layout and when a panel opens.
            // Writing a height then breaks BAS's check for unchanged action data.
            var previous = field.prop("style").height;
            function remember() {
                var current = field.prop("style").height;
                if (current === previous) return;
                var value = Math.round(parseFloat(current));
                if (validHeight(value)) {
                    stored.val(current === editor.initial ? "" : String(value));
                    previous = current;
                }
            }
            editor.remember = remember;
            field.on("mouseup blur", remember);
            if (typeof ResizeObserver !== "undefined" && field[0]) {
                new ResizeObserver(remember).observe(field[0]);
            }
        });
        function collect() {
            var saved = {};
            editors.forEach(function (item) {
                var height = Math.round(parseFloat(item.field.prop("style").height));
                if (validHeight(height)) saved[item.key] = height;
            });
            controls.forEach(function (c) {
                var value = c.kind === "check" ? c.field.prop("checked") : c.field.val();
                if (literal(c) && c.valid(value)) saved[c.id] = value;
            });
            return saved;
        }
        function apply(values) {
            editors.forEach(function (item) {
                if (values === null) item.field.css("height", item.initial);
                else if (validHeight(values[item.key])) item.field.css("height", values[item.key] + "px");
                if (item.remember) item.remember();
            });
            controls.forEach(function (c) {
                if (!literal(c)) return;
                var check = c.kind === "check";
                var v = values === null ? c.field.prop(check ? "defaultChecked" : "defaultValue") : values[c.id];
                if (values !== null && !c.valid(v)) return;
                if (check) c.field.prop("checked", v);
                else c.field.val(v);
                c.field.trigger("change");
            });
        }
        function status(action) {
            panel.find("[data-cp-status]").each(function () {
                this.hidden = this.getAttribute("data-cp-status") !== action;
            });
        }
        if (!editing) {
            try {
                var saved = JSON.parse(window.localStorage.getItem(key));
                if (saved && typeof saved === "object" && !Array.isArray(saved)) apply(saved);
            } catch (_) {
                // Storage may be disabled in an embedded webview. The form still works.
            }
        }
        panel.find('input[name="CpDefaults"]').on("click", function () {
            this.checked = false;
            try {
                if (this.value === "save") {
                    window.localStorage.setItem(key, JSON.stringify(collect()));
                } else {
                    window.localStorage.removeItem(key);
                    apply(null);
                }
                status(this.value);
            } catch (_) {
                status("error");
            }
        });
    }, 0);
})
