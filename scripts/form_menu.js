// The menu is rendered in the toolbox, without a running BAS thread.
(function (config, checkBrowserPreset) {
    window.setTimeout(function () {
        var root = document.getElementById("CpForm" + config.name);
        if (!root || root.getAttribute("data-cp-ready")) return;
        root.setAttribute("data-cp-ready", "true");
        var menu = root.querySelector(".cp-menu");
        function one(s) { return menu.querySelector("[data-cp-" + s + "]"); }
        function each(s, fn) { Array.prototype.forEach.call(root.querySelectorAll(s), fn); }
        function word(key) { return tr(config.words[key]); }
        function note(text) {
            one("note").textContent = text;
            one("note").hidden = !text;
        }
        // BAS can be hosted on a local file origin without clipboard permissions.
        function copy(value) {
            var field = document.createElement("textarea");
            field.style.cssText = "position:fixed;left:-10000px;top:0";
            field.value = value;
            var focus = document.activeElement;
            menu.appendChild(field);
            field.select();
            var ok = false;
            try { ok = document.execCommand("copy"); } catch (ignore) {}
            menu.removeChild(field);
            if (focus) focus.focus();
            note(ok ? word("copied") + " · " + value : word("copy") + " · " + value);
        }
        function show(key) {
            each("[data-cp-tab]", function (b) { b.setAttribute("aria-pressed", String(b.dataset.cpTab === key)); });
            each("[data-cp-panel]", function (el) { el.hidden = el.dataset.cpPanel !== key; });
            note("");
            if (key === "profiles") one("search").focus();
        }
        each("[data-cp-tab],[data-cp-go]", function (b) {
            b.onclick = function () { show(b.dataset.cpTab || b.dataset.cpGo); };
        });
        each("[data-cp-copy]", function (b) { b.onclick = function () { copy(b.dataset.cpCopy); }; });
        ["keydown","keypress","keyup"].forEach(function (name) {
            menu.addEventListener(name, function (e) {
                if (e.key === "Enter" || e.key === " ") e.stopPropagation();
                if (e.key === "Enter" && e.target.tagName === "INPUT") e.preventDefault();
            });
        });

        var platform = "", list = one("list"), latest = one("latest");
        var ordered = config.order.map(function (index) { return config.profiles[index]; });
        function fill() {
            var terms = one("search").value.trim().toLowerCase().split(/\s+/);
            var source = latest.getAttribute("aria-pressed") === "true" ? config.latest : ordered;
            var selected = config.picker && $(root).find("#Profile").val();
            var results = source.filter(function (name) {
                var value = name.toLowerCase();
                return (!platform || value.split("-").some(function (item) {
                    return item === platform || (platform === "android" && /^android\d+$/.test(item));
                })) &&
                    terms.every(function (t) { return value.indexOf(t) >= 0; });
            });
            one("count").textContent = results.length + " / " + config.profiles.length;
            var items = document.createDocumentFragment();
            var label = word(config.picker ? "choose" : "copy");
            results.forEach(function (name) {
                var b = document.createElement("button"), action = document.createElement("span");
                b.type = "button";
                b.dataset.cpName = name;
                b.textContent = name;
                if (selected === name) b.setAttribute("aria-current", "true");
                action.textContent = selected === name ? word("selected") : label;
                b.appendChild(action);
                items.appendChild(b);
            });
            list.textContent = results.length ? "" : word("none");
            list.appendChild(items);
            list.scrollTop = 0;
        }
        one("search").oninput = fill;
        latest.onclick = function () {
            latest.setAttribute("aria-pressed", String(latest.getAttribute("aria-pressed") !== "true"));
            fill();
        };
        one("search").addEventListener("keydown", function (e) {
            if (e.key === "ArrowDown" && list.firstElementChild) {
                e.preventDefault();
                e.stopPropagation();
                list.firstElementChild.focus();
            }
        });
        list.onkeydown = function (e) {
            if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
            e.preventDefault();
            e.stopPropagation();
            var row = e.target.closest("button[data-cp-name]");
            if (!row) return;
            var next = e.key === "ArrowDown" ? row.nextElementSibling : row.previousElementSibling || one("search");
            if (next) next.focus();
        };
        each("[data-cp-platform]", function (b) {
            b.onclick = function () {
                platform = b.dataset.cpPlatform;
                each("[data-cp-platform]", function (x) { x.setAttribute("aria-pressed", String(x === b)); });
                fill();
            };
        });
        var random = one("random"), manualProfile = "";
        function choose(name) {
            var profile = $(root).find("#Profile");
            if (name !== "random" && config.devices && !$(root).find("#Devices").val().trim()) {
                var previous = config.devices.groups[config.devices.index[manualProfile || profile.val()]] || [];
                var next = config.devices.groups[config.devices.index[name]] || [];
                var device = $(root).find("#Device");
                if ((previous.indexOf(device.val()) >= 0 && next.indexOf(device.val()) < 0) ||
                    (device.val() === "random" && !next.length)) {
                    device.val("").trigger("change");
                }
            }
            $(root).find("#UsePreset").prop("checked", true).trigger("change");
            profile.closest(".input-group").find("a.string").first().trigger("click");
            profile.val(name).trigger("input").trigger("change");
            one("picker").open = false;
            note(name === "random" ? "" : name);
        }
        list.onclick = function (e) {
            var b = e.target.closest("button[data-cp-name]");
            if (!b) return;
            if (!config.picker) return copy(b.dataset.cpName);
            choose(b.dataset.cpName);
        };
        if (random) {
            var input = $(root).find("#Profile"), preset = $(root).find("#UsePreset");
            function syncRandom() {
                var value = input.val();
                var active = !root.classList.contains("cp-importing") && (!preset.length || preset.is(":checked")) && value === "random";
                if (config.profiles.indexOf(value) !== -1) manualProfile = value;
                random.setAttribute("aria-pressed", String(active));
                root.classList.toggle("cp-random", active);
            }
            input.on("input change", syncRandom);
            preset.on("change", syncRandom);
            random.onclick = function () {
                choose(this.getAttribute("aria-pressed") === "true" ?
                    (manualProfile || input.prop("defaultValue") || config.profiles[0]) : "random");
            };
            syncRandom();
        }
        // Build the long list only when it is visible.
        if (one("picker")) one("picker").ontoggle = function () {
            if (this.open) { fill(); one("search").focus(); }
        };
        else {
            if (!one('panel="profiles"').hidden) fill();
            one("search").onfocus = function () { if (!list.childElementCount) fill(); };
        }

        if (one("update")) one("update").onclick = function () {
            var b = this, output = one("release"), request = new XMLHttpRequest();
            b.disabled = true;
            output.textContent = word("loading");
            function done(text) { output.textContent = text; b.disabled = false; }
            function failed() { done(word("error")); }
            request.onerror = request.ontimeout = request.onabort = failed;
            request.onload = function () {
                try {
                    var data = JSON.parse(request.responseText);
                    var tag = /^v(\d+)\.(\d+)\.0$/.exec(data.tag_name);
                    if (request.status !== 200 || !tag || data.draft || data.prerelease) return failed();
                    var local = config.version.split(".");
                    var newer = +tag[1] > +local[0] || (+tag[1] === +local[0] && +tag[2] > +local[1]);
                    done(word(newer ? "newer" : "latest") + " · " + tag[0]);
                } catch (ignore) { failed(); }
            };
            try {
                request.open("GET", "https://api.github.com/repos/int3re/curlpro-bas/releases/latest");
                request.timeout = 10000;
                request.send();
            } catch (ignore) { failed(); }
        };

        var fields = $(root);
        var picker = root.querySelector("#CpDeviceList"), imported = null;
        function profileDevices(p) {
            if (p && p.devices) return p.devices.map(function (item) { return item.name; });
            if (!config.devices) return [];
            var base = p ? p.based_on : fields.find("#Profile").val();
            return config.devices.groups[config.devices.index[base]] || [];
        }
        if (config.picker) {
            var panel = root.querySelector(".cp-import"), output = panel.querySelector("output");
            var enabled = fields.find("#UseBrowserPreset"), source = fields.find("#BrowserPreset");
            var quick = one("quick"), summary = panel.querySelector("[data-cp-summary]");
            var clear = panel.querySelector("[data-cp-clear]"), sample = panel.querySelector("[data-cp-sample]"), reading = 0;
            function report(problem) {
                if (!enabled.is(":checked")) return note(word(problem));
                output.setAttribute("data-invalid", "true");
                output.textContent = word(problem) + (source.val() ? " · " + word("retained") : "");
            }
            function refresh() {
                reading++;
                var active = enabled.is(":checked");
                root.classList.toggle("cp-importing", active);
                panel.hidden = !active;
                summary.hidden = true;
                imported = null;
                clear.hidden = !source.val();
                sample.hidden = !clear.hidden;
                if (!active) return;
                var preview = checkBrowserPreset(source.val(), config.profiles);
                output.removeAttribute("data-invalid");
                if (preview.error) {
                    if (preview.error !== "missing") output.setAttribute("data-invalid", "true");
                    output.textContent = word(preview.error);
                    return;
                }
                imported = preview.profile;
                if (preview.converted) {
                    if (source.val() !== preview.input) source.val(preview.input);
                    summary.hidden = false;
                    summary.querySelector("[data-cp-stats]").textContent =
                        "HTTP/2 SETTINGS · " + (imported.http2.settings || []).length +
                        "   /   WINDOW_UPDATE · " + (imported.http2.connection_window_update || 0) +
                        "   /   Client Hints · " + Object.keys(imported.client_hints.values).length +
                        "   /   ECH · " + preview.ech +
                        (preview.ml.length ? "   /   ML-DSA · " + preview.ml.join(", ") : "");
                    output.textContent = "Fundata → " + imported.name + " · " + word("tlsImported") +
                        (preview.dynamic ? " · " + word("dynamicSkipped") + " " + preview.dynamic : "");
                    return;
                }
                var count = profileDevices(imported).length;
                output.textContent = (imported.name || "inline") +
                    (imported.based_on ? " ← " + imported.based_on : "") +
                    (count ? " · " + word("devices") + "\u00a0" + count : "");
            }
            function applyImport(value) {
                var preview = checkBrowserPreset(value, config.profiles);
                if (preview.error) return report(preview.error);
                note("");
                source.val(preview.input || value);
                if (!enabled.is(":checked")) enabled.prop("checked", true).trigger("change");
                source.trigger("input").trigger("change").focus();
                source[0].scrollTop = 0;
            }
            // Read only a user-initiated paste into a profile control. Keep
            // normal editing and the selected built-in profile intact.
            fields.on("paste", "[data-cp-quick],#Profile,#BrowserPreset", function (event) {
                var clipboard = (event.originalEvent || event).clipboardData;
                if (!clipboard) return;
                var value = clipboard.getData("text/plain");
                if (this !== quick && !(/^\s*\{/.test(value) && /"httpversion"\s*:/.test(value)) &&
                    !(/^\s*</.test(value) && value.indexOf("presetOutput") >= 0)) return;
                event.preventDefault();
                reading++;
                applyImport(value);
            });
            quick.oninput = function () {
                var value = quick.value;
                quick.value = "";
                if (value) applyImport(value);
            };
            function loadFile(files) {
                var ticket = ++reading;
                if (!files || files.length !== 1) return report("readError");
                if (files[0].size > 1048576) return report("large");
                var reader = new FileReader();
                reader.onerror = function () { if (ticket === reading) report("readError"); };
                reader.onload = function () {
                    if (ticket !== reading || !document.contains(panel)) return;
                    var value;
                    try { value = new TextDecoder("utf-8", {fatal:true}).decode(reader.result); }
                    catch (ignore) { return report("readError"); }
                    applyImport(value);
                };
                reader.readAsArrayBuffer(files[0]);
            }
            panel.querySelector("[data-cp-file]").onclick = function () {
                var file = document.createElement("input");
                file.type = "file";
                file.accept = ".json,.txt,.html,.htm,application/json,text/plain,text/html";
                file.onchange = function () { if (file.files.length) loadFile(file.files); };
                file.click();
            };
            quick.ondragover = function (e) { e.preventDefault(); };
            quick.ondrop = panel.ondrop = function (e) {
                if (!e.dataTransfer.files.length) return;
                e.preventDefault();
                panel.classList.remove("cp-drag");
                loadFile(e.dataTransfer.files);
            };
            panel.ondragover = function (e) { e.preventDefault(); panel.classList.add("cp-drag"); };
            panel.ondragleave = function () { panel.classList.remove("cp-drag"); };
            clear.onclick = function () { source.val("").trigger("input").trigger("change").focus(); };
            sample.onclick = function () {
                if (source.val()) return;
                var name = fields.find("#Profile").val();
                if (config.profiles.indexOf(name) < 0) name = fields.find("#Profile").prop("defaultValue");
                if (config.profiles.indexOf(name) < 0) name = config.profiles[0];
                source.val(JSON.stringify({name:"local-test", based_on:name}, null, 2)).trigger("input").trigger("change").focus();
            };
            source.on("input change", refresh);
            enabled.on("change", function () {
                refresh();
                fields.find("#Profile").trigger("change");
            });
            refresh();
            fields.find("#Profile").trigger("change");
        }
        if (!one("option")) return;
        var customPreset = fields.find("#CustomPreset");
        if (customPreset.length) {
            var assist = $('<div class="cp-preset-assist">').insertAfter(customPreset.closest("[data-preserve-id]").length ?
                customPreset.closest("[data-preserve-id]") : customPreset.closest(".input-group"));
            $("<small>").text(word("preset_help")).appendTo(assist);
            var status = $('<output aria-live="polite">').appendTo(assist);
            var example = $('<button type="button" class="cp-chip">').text(word("sample")).appendTo(assist);
            function dynamicPreset() {
                return fields.find('[data-selector-id="CustomPreset"]').text().trim() === "expression" ||
                    /\[\[|\{\{/.test(customPreset.val());
            }
            function checkPreset() {
                var src = customPreset.val().trim(), message = "", invalid = false;
                assist.prop("hidden", !fields.find("#CustomPresetEnabled").is(":checked"));
                example.prop("hidden", !!src || dynamicPreset());
                if (dynamicPreset()) message = "runtime";
                else if (src) {
                    try {
                        var value = JSON.parse(src);
                        var profileKey = value && Object.keys(value).find(function (key) { return key.toLowerCase() === "profile"; });
                        if (new Blob([src]).size > 65536) message = "oversize";
                        else if (!value || Array.isArray(value) || typeof value !== "object") message = "object";
                        else if (profileKey && value[profileKey] !== "random" && config.profiles.indexOf(value[profileKey]) < 0) message = "unknown";
                        else message = "valid";
                    } catch (ignore) { message = "invalid"; }
                    invalid = message !== "valid";
                }
                status.text(message ? word(message) : "").attr("data-invalid", invalid ? "true" : null);
            }
            example.on("click", function () {
                if (dynamicPreset() || customPreset.val().trim()) return;
                customPreset.val('{"Timeout":45,"MaxRedirects":5,"UseKeepAlive":true}').trigger("input").trigger("change").focus();
            });
            fields.on("input change", "#CustomPreset,#CustomPresetEnabled", checkPreset);
            fields.on("click", 'a[data-result="CustomPreset"]', function () {window.setTimeout(checkPreset, 0);});
            checkPreset();
        }
        var manual = false, deviceInput = root.querySelector("[data-cp-manual]");
        function devices() {
            var names = enabled.is(":checked") && !imported ? [] : profileDevices(imported);
            var custom = fields.find("#Devices").val().trim();
            if (custom) {
                try {
                    names = JSON.parse(custom).map(function (item) { return item.name; });
                    if (!names.every(function (s) { return typeof s === "string" && s; })) names = [];
                } catch (ignore) { names = []; }
            }
            picker.parentNode.hidden = !names.length;
            picker.textContent = "";
            picker.add(new Option(word("default"), ""));
            picker.add(new Option(word("random"), "random"));
            names.forEach(function (name) { picker.add(new Option(name, name)); });
            var current = fields.find("#Device").val();
            var unknown = current && current !== "random" && names.indexOf(current) < 0;
            picker.add(new Option(word("manual"), "__manual"));
            picker.value = manual || unknown ? "__manual" : current;
            deviceInput.hidden = !picker.parentNode.hidden && picker.value !== "__manual";
        }
        fields.find("#Profile,#Devices,#Device,#BrowserPreset").on("input change", devices);
        picker.onchange = function () {
            var value = picker.value, device = fields.find("#Device");
            manual = value === "__manual";
            if (manual) {
                deviceInput.hidden = false;
                device.trigger("focus");
                return;
            }
            device.closest(".input-group").find("a.string").first().trigger("click");
            device.val(value).trigger("input").trigger("change");
        };
        devices();
        var groups = [], searching = false, expand = one("expand");
        each("[data-cp-group]", function (el) {
            var head = el.querySelector(".toolbox-section-heading");
            if (!head) return;
            var entries = [];
            Array.prototype.forEach.call(el.querySelectorAll("[data-preserve-id]"), function (field) {
                var captions = Array.prototype.map.call(field.querySelectorAll("label,.input-group-addon"),
                    function (title) { return title.textContent; });
                entries.push({el:field, text:(field.dataset.preserveId + " " + captions.join(" ")).toLowerCase()});
            });
            groups.push({el:el, head:head, items:entries,
                text:(head.textContent + " " + el.dataset.cpGroup).toLowerCase()});
        });
        function opened(g) { return g.head.classList.contains("is-open"); }
        function visibleGroups() {
            return groups.filter(function (g) {
                return !root.classList.contains("cp-random") || !/^Device /.test(g.el.dataset.cpGroup);
            });
        }
        function open(g, value) {
            if (opened(g) !== value) g.head.querySelector("input[type=checkbox]").click();
        }
        function expandLabel(all) {
            expand.setAttribute("aria-expanded", String(all));
            expand.textContent = word(all ? "collapse" : "expand");
        }
        function filterOptions() {
            var query = one("option").value.trim().toLowerCase(), count = 0;
            var available = visibleGroups();
            groups.forEach(function (g) {
                if (!searching && query) g.previous = opened(g);
                var match = !query || g.text.indexOf(query) !== -1;
                g.items.forEach(function (item) {
                    var hit = query && item.text.indexOf(query) !== -1;
                    if (hit) item.el.setAttribute("data-cp-hit", "");
                    else item.el.removeAttribute("data-cp-hit");
                    if (hit) match = true;
                });
                g.el.hidden = !match;
                if (match && available.indexOf(g) >= 0) count++;
                if (query || searching) open(g, query ? match : g.previous);
            });
            searching = !!query;
            one("empty").hidden = count > 0;
            expand.hidden = searching;
            expandLabel(available.every(opened));
        }
        one("option").oninput = filterOptions;
        fields.on("input change", "#Profile,#UsePreset", filterOptions);
        expand.onclick = function () {
            var available = visibleGroups(), all = !available.every(opened);
            available.forEach(function (g) { open(g, all); });
            expandLabel(all);
        };
        groups.forEach(function (g) {
            function resize() {
                g.el.classList.toggle("cp-open", opened(g));
                expandLabel(visibleGroups().every(opened));
            }
            new MutationObserver(resize).observe(g.head, {attributes:true, attributeFilter:["class"]});
            resize();
        });
    }, 0);
})
