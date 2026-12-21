// The menu is rendered in the toolbox, without a running BAS thread.
(function (config) {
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

        var platform = "", list = one("list");
        function fill() {
            var terms = one("search").value.trim().toLowerCase().split(/\s+/);
            var results = config.profiles.filter(function (name) {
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
                action.textContent = label;
                b.appendChild(action);
                items.appendChild(b);
            });
            list.textContent = results.length ? "" : word("none");
            list.appendChild(items);
            list.scrollTop = 0;
        }
        one("search").oninput = fill;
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
                var active = (!preset.length || preset.is(":checked")) && value === "random";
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
        if (one("picker")) one("picker").ontoggle = function () { if (this.open) fill(); };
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

        if (!one("option")) return;
        var picker = root.querySelector("#CpDeviceList");
        var fields = $(root);
        var manual = false, deviceInput = root.querySelector("[data-cp-manual]");
        function devices() {
            var profile = fields.find("#Profile").val();
            var data = config.devices;
            var names = data.groups[data.index[profile]] || [];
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
        fields.find("#Profile,#Devices,#Device").on("input change", devices);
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
        function open(g, value) {
            if (opened(g) !== value) g.head.querySelector("input[type=checkbox]").click();
        }
        function expandLabel(all) {
            expand.setAttribute("aria-expanded", String(all));
            expand.textContent = word(all ? "collapse" : "expand");
        }
        one("option").oninput = function () {
            var query = this.value.trim().toLowerCase(), count = 0;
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
                if (match) count++;
                if (query || searching) open(g, query ? match : g.previous);
            });
            searching = !!query;
            one("empty").hidden = count > 0;
            expand.hidden = searching;
            expandLabel(groups.every(opened));
        };
        expand.onclick = function () {
            var all = !groups.every(opened);
            groups.forEach(function (g) { open(g, all); });
            expandLabel(all);
        };
        groups.forEach(function (g) {
            g.head.addEventListener("click", function () {
                window.setTimeout(function () { expandLabel(groups.every(opened)); }, 0);
            });
        });
    }, 0);
})
