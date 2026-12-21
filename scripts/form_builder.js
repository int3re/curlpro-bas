// The BAS constructors remain the only persisted controls. Rows are a view of
// the source text and never contain an editor ID, a name or a file input.
(function (config) {
    var types = ["application/octet-stream", "text/plain", "application/json", "image/png", "image/jpeg", "application/pdf"];

    function element(parent, tag, role, text) {
        var node = document.createElement(tag);
        if (role) node.setAttribute("data-cp-field", role);
        if (text) node.textContent = text;
        parent.appendChild(node);
        return node;
    }

    // BAS themes can override the browser's default [hidden] rule for buttons.
    function hide(node, value) {
        node.hidden = value;
        node.style.display = value ? "none" : "";
    }

    function button(parent, role, text, click) {
        var node = element(parent, "button", role, text);
        node.type = "button";
        node.className = "btn btn-default btn-sm";
        node.onclick = click;
        return node;
    }

    function edit(parent, key, title, value, change, lines) {
        var node = element(parent, lines ? "textarea" : "input", key);
        node.className = "form-control input-sm";
        node.placeholder = title;
        node.setAttribute("aria-label", title);
        node.autocomplete = "off";
        node.spellcheck = false;
        if (lines) {
            node.rows = lines;
            node.style.resize = "vertical";
        }
        node.value = value;
        node.oninput = function () { change(node.value, node); };
        return node;
    }

    function select(parent, role, title, choices, value, change) {
        var node = element(parent, "select", role);
        node.className = "form-control input-sm";
        node.setAttribute("aria-label", title);
        choices.forEach(function (item) { element(node, "option", "", item[1]).value = item[0]; });
        node.value = value;
        node.onchange = function () { change(node.value); };
        return node;
    }

    function isFile(item) {
        return typeof item.base64 === "string";
    }

    function parse(text, advanced) {
        if (!text.trim()) return {items: []};
        if (!advanced) {
            var pairs = [];
            var lines = text.split(/\r?\n/);
            for (var i = 0; i < lines.length; i++) {
                if (!lines[i].trim()) continue;
                var pos = lines[i].indexOf("=");
                var name = lines[i].slice(0, pos).trim();
                if (pos < 1 || !name) return null;
                pairs.push({name: name, value: lines[i].slice(pos + 1)});
            }
            return {items: pairs};
        }
        var body;
        try { body = JSON.parse(text); } catch (_) { return null; }
        if (!body || typeof body !== "object") return null;
        // JSON.parse keeps just the last occurrence of a key. Switching to
        // the table would silently drop earlier entries on the first edit.
        var members = 0;
        text.replace(/"(?:\\.|[^"\\])*"\s*(:)?/g, function (_, colon) {
            if (colon) members++;
            return _;
        });
        if (!Array.isArray(body)) {
            var keys = Object.keys(body);
            if (members !== keys.length) return null;
            if (!keys.every(function (k) { return typeof body[k] === "string"; })) return null;
            return {object: true, items: keys.map(function (name) { return {name: name, value: body[name]}; })};
        }
        // Never discard unknown properties or convert typed data into strings.
        var valid = body.every(function (item) {
            if (!item || typeof item.name !== "string") return false;
            members -= Object.keys(item).length;
            var allowed = isFile(item) ? ["name", "filename", "base64", "contentType"] : ["name", "value"];
            return Object.keys(item).every(function (k) {
                return allowed.indexOf(k) >= 0 && typeof item[k] === "string";
            }) && (isFile(item) ? typeof item.filename === "string" : typeof item.value === "string");
        });
        return valid && members === 0 ? {items: body} : null;
    }

    function serialize(model, advanced) {
        if (!advanced) {
            return model.items.map(function (item) { return item.name + "=" + item.value; }).join("\n");
        }
        if (!model.object) return JSON.stringify(model.items);
        var obj = Object.create(null);
        model.items.forEach(function (item) { obj[item.name] = item.value; });
        return JSON.stringify(obj);
    }

    function install(root, mode, key) {
        var advanced = mode === "advanced";
        var holder = root.querySelector('[data-visible-if-checked="CpBody' + mode + '"]');
        var input = root.querySelector("#" + key);
        var bodyMode = root.querySelector("#BodyMode");
        var contentType = root.querySelector("#ContentType");
        if (!input || !holder || !bodyMode || !contentType || holder.querySelector("[data-cp-builder]")) return;

        var source = document.createElement("div");
        while (holder.firstChild) source.appendChild(holder.firstChild);
        var area = element(holder, "div", "builder");
        area.setAttribute("data-cp-builder", mode);
        area.style.cssText = "clear:both;margin:4px 15px 6px";
        holder.appendChild(source);
        var grid = element(area, "table", "grid");
        grid.className = "table table-condensed";
        grid.style.cssText = "table-layout:fixed;margin-bottom:4px";
        var heading = element(element(grid, "thead"), "tr");
        element(heading, "th", "", config.field).style.width = advanced ? "24%" : "30%";
        if (advanced) element(heading, "th", "", config.kind).style.width = "16%";
        element(heading, "th", "", config.value);
        element(heading, "th").style.width = "42px";
        var rows = element(grid, "tbody");
        var bar = element(area, "div", "bar");
        bar.style.cssText = "display:flex;align-items:center;gap:6px;flex-wrap:wrap";
        var add = button(bar, "add", "+ " + config.insert, function () { append(false); });
        var addFile = advanced && button(bar, "addFile", "+ " + config.insertFile, function () { append(true); });
        var toggle = button(bar, "toggle", config.source, function () {
            showSource = !showSource;
            refresh();
        });
        toggle.style.marginLeft = "auto";
        var note = element(area, "small", "hint");
        note.className = "text-muted";
        note.setAttribute("role", "status");
        var model, writing = false, showSource = false;
        var fileOptions = new WeakMap();

        function selector(id) { return root.querySelector('[data-selector-id="' + id + '"]'); }
        function literal(id) {
            var marker = selector(id);
            return !marker || marker.textContent.trim() === "string";
        }

        function hint() {
            if (model && model.object) return config.object;
            if (model && model.items.some(isFile) &&
                (!literal("ContentType") || !/^multipart\/form-data(?:\s*;|$)/i.test(contentType.value))) {
                return config.multipart;
            }
            return "";
        }

        function write() {
            if (!literal(key) || showSource || bodyMode.value !== mode) return;
            writing = true;
            try {
                $(input).val(serialize(model, advanced)).trigger("input").trigger("change");
                note.textContent = hint();
            } finally { writing = false; }
        }

        // Only change a standard literal choice on an explicit file action.
        // Leave expressions, variable references and custom media types alone.
        function chooseMultipart() {
            if (literal("ContentType") && /^(?:application\/(?:x-www-form-urlencoded|json)|text\/plain|application\/octet-stream)?$/i.test(contentType.value)) {
                $(contentType).val("multipart/form-data").trigger("input").trigger("change");
            }
        }

        function append(file) {
            if (!model || (file && model.object)) return;
            if (file) chooseMultipart();
            var name = "";
            if (model.object) {
                var n = model.items.length;
                do { name = "field" + (++n); } while (model.items.some(function (item) { return item.name === name; }));
            }
            var item = file ? {name: name, filename: "", base64: "", contentType: types[0]} : {name: name, value: ""};
            model.items.push(item);
            write();
            renderRow(item).focus();
        }

        function fileInputs(parent, item) {
            var meta = element(parent, "div");
            meta.style.cssText = "display:flex;gap:4px;margin-bottom:4px";
            edit(meta, "filename", config.filename, item.filename, function (value) {
                item.filename = value;
                write();
            });
            var choices = types.map(function (v) { return [v, v]; });
            choices.push(["custom", config.custom]);
            var type = item.contentType || types[0];
            var selection = types.indexOf(type) < 0 ? "custom" : type;
            select(meta, "mime", config.mime, choices, selection, function (value) {
                hide(manual, value !== "custom");
                item.contentType = manual.hidden ? value : manual.value;
                write();
                if (!manual.hidden) manual.focus();
            });
            var manual = edit(parent, "contentType", config.mime, selection === "custom" ? type : "", function (value) {
                item.contentType = value;
                write();
            });
            hide(manual, selection !== "custom");
            edit(parent, "base64", config.data, item.base64, function (value) {
                item.base64 = value;
                write();
            }, 2);
        }

        function renderRow(item) {
            var row = element(rows, "tr", "row");
            var name = edit(element(row, "td"), "name", config.field, item.name, function (v, node) {
                if (!advanced && v.indexOf("=") >= 0) {
                    node.value = item.name;
                    note.textContent = config.invalidName;
                    return;
                }
                if (model.object && model.items.some(function (other) {return other !== item && other.name === v;})) {
                    node.value = item.name;
                    note.textContent = config.duplicate;
                    return;
                }
                item.name = v;
                write();
            });
            if (advanced) {
                var kind = select(element(row, "td"), "kind", config.kind,
                    [["text", config.text], ["file", config.file]], isFile(item) ? "file" : "text",
                    function (value) {
                        if (value === "file") {
                            chooseMultipart();
                            var saved = fileOptions.get(item);
                            item.base64 = item.value;
                            delete item.value;
                            item.filename = saved ? saved.filename : "";
                            item.contentType = saved ? saved.contentType : types[0];
                        } else {
                            fileOptions.set(item, {filename: item.filename, contentType: item.contentType});
                            item.value = item.base64;
                            delete item.base64;
                            delete item.filename;
                            delete item.contentType;
                        }
                        write();
                        render();
                    });
                kind.disabled = !!model.object;
            }
            var value = element(row, "td");
            if (isFile(item)) {
                fileInputs(value, item);
            } else {
                edit(value, "value", config.value, item.value, function (v) {
                    item.value = v;
                    write();
                }, advanced ? 2 : 0);
            }
            var remove = button(element(row, "td"), "remove", "×", function () {
                model.items.splice(model.items.indexOf(item), 1);
                write();
                render();
            });
            remove.title = config.remove;
            remove.setAttribute("aria-label", config.remove);
            return name;
        }

        function render() {
            rows.textContent = "";
            model.items.forEach(renderRow);
        }

        function refresh() {
            if (writing) return;
            var active = bodyMode.value === mode;
            hide(area, !active);
            hide(source, !active);
            if (!active) return;
            var editable = literal(key);
            model = editable ? parse(input.value, advanced) : null;
            var view = !!model && !showSource;
            hide(source, view);
            hide(grid, !view);
            hide(add, !view);
            if (addFile) hide(addFile, !view || !!model.object);
            hide(toggle, !model);
            toggle.textContent = view ? config.source : config.table;
            note.textContent = !editable ? config.literal : !model ? (advanced ? config.invalidJson : config.invalidPairs) : hint();
            if (view) render();
        }

        $(bodyMode).on("change", refresh);
        $(input).on("input change", function () {
            // Keep the text editor open while its contents are being typed.
            if (!writing && !source.hidden && bodyMode.value === mode) showSource = true;
            refresh();
        });
        $(contentType).on("input change", function () {
            if (model && !showSource) note.textContent = hint();
        });
        var marker = selector(key);
        if (marker && typeof MutationObserver !== "undefined") {
            new MutationObserver(refresh).observe(marker, {childList:true, characterData:true, subtree:true});
        }
        refresh();
    }

    window.setTimeout(function () {
        var root = document.getElementById("CpForm" + config.name);
        if (!root) return;
        install(root, "pairs", "FormFields");
        install(root, "advanced", "FormBuilder");
    }, 0);
})
