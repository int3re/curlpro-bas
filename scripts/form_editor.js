// Only literal HTTP(S) paths, supported methods and predefined media types.
// Do not evaluate pasted code or retain arbitrary headers, body or query values.
(function (config) {
    function mediaType(value) {
        if (typeof value !== "string") return "";
        var type = value.split(";")[0].trim().toLowerCase();
        return /^(application\/(?:json|x-www-form-urlencoded|octet-stream)|text\/plain|multipart\/form-data)$/.test(type) ? type : "";
    }

    function headerType(line) {
        var match = /^content-type:[ \t]*([^\r\n]+)/i.exec(line);
        return match ? mediaType(match[1]) : "";
    }

    // Keep --option="quoted value" and -H'Name: value' in a single token.
    // Never evaluate shell syntax or accept an unfinished quotation.
    function curlTokens(text) {
        text = text.replace(/(?:\\|\^)\r?\n/g, " ");
        var tokens = [], part = "", quote = "", started = false;
        for (var i = 0; i < text.length; i++) {
            var ch = text.charAt(i);
            if (quote) {
                if (ch === quote) quote = "";
                else if (quote === '"' && ch === "\\" && /["\\]/.test(text.charAt(i + 1))) part += text.charAt(++i);
                else part += ch;
            } else if (/\s/.test(ch)) {
                if (started) tokens.push(part);
                part = "";
                started = false;
            } else {
                started = true;
                if (ch === "'" || ch === '"') quote = ch;
                else part += ch;
            }
        }
        if (quote) return null;
        if (started) tokens.push(part);
        return tokens;
    }

    function parseCurl(text) {
        var tokens = curlTokens(text);
        var url, method, type = "", hasBody = false, query = false;
        if (!tokens) return null;
        for (var i = 1; i < tokens.length; ++i) {
            var item = tokens[i];
            if (item === "-X" || item === "--request") {
                method = tokens[++i];
                if (!method) return null;
            } else if (/^(?:-X|--request=)[a-zA-Z]+$/.test(item)) {
                method = item.replace(/^(?:-X|--request=)/, "");
            } else if (item === "-H" || item === "--header") {
                if (!tokens[++i]) return null;
                type = headerType(tokens[i]) || type;
            } else if (/^(?:-H|--header=)/.test(item)) {
                type = headerType(item.replace(/^(?:-H|--header=)/, "")) || type;
            } else if (/^(?:-b|--cookie|-A|--user-agent|-e|--referer)$/.test(item)) {
                if (!tokens[++i]) return null;
            } else if (/^(?:-[dF]|--(?:form|data(?:-raw|-binary|-urlencode)?|json)(?:=|$))/.test(item)) {
                hasBody = true;
                if (/^--json/.test(item) && !type) type = "application/json";
                if (/^(?:-F|--form)/.test(item) && !type) type = "multipart/form-data";
                if ((item.length === 2 || (item.slice(0, 2) === "--" && item.indexOf("=") < 0)) &&
                    ++i >= tokens.length) return null;
            } else if (item === "-G" || item === "--get") {
                query = true;
            } else if (item === "-I" || item === "--head") {
                method = "HEAD";
            } else if (/^(?:--compressed|--location|--silent|-[sSL]+)$/.test(item)) {
                continue;
            } else {
                if (url !== undefined) return null;
                url = item === "--url" ? tokens[++i] : item.replace(/^--url=/, "");
                if (!url) return null;
            }
        }
        return {url: url, method: method || (hasBody && !query ? "POST" : "GET"), type: type};
    }

    function parseRequest(text) {
        if (/^curl(?:\.exe)?\s/i.test(text)) return parseCurl(text);
        var fetch = /^fetch\s*\(\s*(["'])([^'"\s\\]+)\1\s*(?:,\s*(\{[\s\S]*\}))?\s*\)\s*;?$/i.exec(text);
        if (fetch) {
            // Accept the JSON options used by "Copy as fetch". Reject JS expressions.
            var options = JSON.parse(fetch[3] || "{}");
            var headers = options.headers || {};
            var key = Object.keys(headers).filter(function (name) { return name.toLowerCase() === "content-type"; })[0];
            return {url: fetch[2], method: options.method || "GET", type: key && mediaType(headers[key])};
        }
        var first = /^([A-Z]+)\s+(\S+)\s+HTTP\/[0-9.]+\r?$/m.exec(text);
        if (!first || first.index !== 0) return null;
        var address = first[2];
        if (address.charAt(0) === "/") {
            var host = /^Host:[ \t]*([a-z0-9.-]+(?::\d+)?)\s*$/im.exec(text.split(/\r?\n\r?\n/)[0]);
            if (!host) return null;
            address = "https://" + host[1] + address;
        }
        var type = /^content-type:[^\r\n]*/im.exec(text.split(/\r?\n\r?\n/)[0]);
        return {url: address, method: first[1], type: type && headerType(type[0])};
    }

    function cleanRequest(text) {
        var parsed = parseRequest(text);
        if (!parsed || typeof parsed.method !== "string" || !/^https?:\/\//i.test(parsed.url)) return null;
        var method = parsed.method.toUpperCase();
        if (!/^(GET|HEAD|OPTIONS|POST|PUT|PATCH|DELETE)$/.test(method)) return null;
        if (config.name === "Get" && /^(POST|PUT|PATCH)$/.test(method)) return null;
        if (config.name === "Post" && /^(GET|HEAD|OPTIONS)$/.test(method)) return null;
        var address = parsed.url.split(/[?#]/)[0];
        // No userinfo, escapes, BAS interpolation markers, or shell expressions.
        if (!/^https?:\/\/[a-z0-9.-]+(?::\d+)?(?:\/[a-z0-9._~/-]*)?$/i.test(address)) return null;
        var url = new URL(address);
        return {method: method, url: url.origin + url.pathname, type: parsed.type};
    }

    function numberLines(field) {
        var gutter = document.createElement("span");
        gutter.setAttribute("aria-hidden", "true");
        gutter.style.cssText = "position:absolute;top:1px;left:1px;width:32px;padding:5px 7px 0 0;text-align:right;overflow:hidden;pointer-events:none;z-index:4;white-space:pre;background:#f1f6f9;color:#526c7c;font:12px/17px Consolas,monospace";
        field.classList.add("cp-lined");
        field.style.cssText += ";font:12px/17px Consolas,monospace;padding:5px 7px 5px 41px;white-space:pre;overflow:auto";
        field.parentNode.appendChild(gutter);
        function update() {
            if (!field.clientHeight) return;
            var first = Math.floor(field.scrollTop / 17);
            var count = Math.ceil(field.clientHeight / 17) + 1;
            var text = field.value || (config.name === "SetHeader" ? field.placeholder : "");
            var lines = [], total = text.split("\n").length;
            for (var i = first + 1; i <= Math.min(total, first + count); ++i) lines.push(i);
            gutter.style.height = field.clientHeight + "px";
            gutter.textContent = lines.join("\n");
            gutter.scrollTop = field.scrollTop % 17;
        }
        $(field).on("input change scroll focus", update);
        if (typeof ResizeObserver !== "undefined") new ResizeObserver(update).observe(field);
        update();
    }

    window.setTimeout(function () {
        var root = $("#CpForm" + config.name);
        if (!root.length || root.data("cpEditor")) return;
        root.data("cpEditor", true);
        if (config.name === "SetHeader" && typeof _GobalModel !== "undefined" &&
            _GobalModel.attributes && !_GobalModel.attributes.isedit) {
            root.find("[data-cp-single]").hide();
        }
        root.find("textarea#Headers, textarea#Body, textarea#FormFields, textarea#FormBuilder, textarea#Code").each(function () {
            if (this.id === "Headers") this.placeholder = config.headerHint;
            if (this.id === "Body") {
                this.placeholder = "";
                // Keep expression mode available without a dedicated 34px row.
                var chooser = $(this).closest(".input-group").find(".dropdown-input-type");
                chooser.css({position:"absolute", right:"1px", top:"1px", width:"auto", zIndex:5});
                chooser.addClass("cp-body-type");
                function showType() {
                    chooser.toggleClass("cp-expression", root.find('[data-selector-id="Body"]').text().trim() !== "string");
                }
                $(this).on("change blur", showType);
                showType();
            }
            numberLines(this);
        });
        var url = root.find("#Url"), message = root.find("[data-cp-paste-error]");
        url.on("input", function () { message.prop("hidden", true); });
        url.on("paste", function (event) {
            var original = event.originalEvent || event;
            if (this.value || !original.clipboardData) return;
            var text = original.clipboardData.getData("text/plain").trim();
            if (!/^(?:curl(?:\.exe)?\s|fetch\s*\(|[A-Z]+\s+\S+\s+HTTP\/)/i.test(text)) return;
            event.preventDefault();
            message.prop("hidden", false);
            if (text.length > 262144) return;
            try {
                var parsed = cleanRequest(text);
                if (!parsed) return;
                if (root.find('[data-selector-id="Url"]').text().trim() !== "string" ||
                    root.find('[data-selector-id="Method"]').text().trim() !== "string") return;
                root.find("#Method").val(parsed.method).trigger("change");
                var contentType = root.find("#ContentType");
                if (parsed.type && contentType.length &&
                    root.find('[data-selector-id="ContentType"]').text().trim() === "string" &&
                    (!contentType.val() || contentType.val() === contentType.prop("defaultValue"))) {
                    contentType.val(parsed.type).trigger("change");
                }
                url.val(parsed.url).trigger("input").trigger("change");
            } catch (_) {
                // Invalid JSON, unsupported command or URL. Keep the form unchanged.
            }
        });
    }, 0);
})
