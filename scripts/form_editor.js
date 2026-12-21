// Import only literal HTTP(S) addresses and known methods. No code execution,
// clipboard access outside a paste event, or copying of headers and body values.
(function (config) {
    function parseCurl(text) {
        var tokens = text.replace(/(?:\\|\^)\r?\n/g, " ").match(/'[^']*'|"(?:\\.|[^"\\])*"|[^\s'"]+/g);
        var url, method, hasBody = false;
        if (!tokens) return null;
        function unquote(s) {
            if (!s || !/^['"]/.test(s)) return s;
            return s.slice(1, -1);
        }
        for (var i = 1; i < tokens.length; ++i) {
            var item = unquote(tokens[i]);
            if (item === "-X" || item === "--request") {
                method = unquote(tokens[++i]);
                if (!method) return null;
            } else if (/^-X[A-Z]+$/.test(item)) {
                method = item.slice(2);
            } else if (/^(?:-H|--header|-b|--cookie|-A|--user-agent|-e|--referer)$/.test(item)) {
                if (!tokens[++i]) return null;
            } else if (/^(?:-d|-F|--form|--data(?:-raw|-binary|-urlencode)?|--json)$/.test(item)) {
                hasBody = true;
                if (!tokens[++i]) return null;
            } else if (item === "-I" || item === "--head") {
                method = "HEAD";
            } else if (/^(?:--compressed|--location|--silent|-[sSL]+)$/.test(item)) {
                continue;
            } else {
                if (url) return null;
                url = item === "--url" ? unquote(tokens[++i]) : item;
            }
        }
        return {url: url, method: method || (hasBody ? "POST" : "GET")};
    }

    function parseRequest(text) {
        if (/^curl(?:\.exe)?\s/i.test(text)) return parseCurl(text);
        var fetch = /^fetch\s*\(\s*(["'])([^'"\s\\]+)\1\s*(?:,\s*(\{[\s\S]*\}))?\s*\)\s*;?$/i.exec(text);
        if (fetch) {
            // Accept the JSON options used by "Copy as fetch". Reject JS expressions.
            var options = JSON.parse(fetch[3] || "{}");
            return {url: fetch[2], method: options.method || "GET"};
        }
        var first = /^([A-Z]+)\s+(\S+)\s+HTTP\/[0-9.]+\r?$/m.exec(text);
        if (!first || first.index !== 0) return null;
        var address = first[2];
        if (address.charAt(0) === "/") {
            var host = /^Host:[ \t]*([a-z0-9.-]+(?::\d+)?)\s*$/im.exec(text.split(/\r?\n\r?\n/)[0]);
            if (!host) return null;
            address = "https://" + host[1] + address;
        }
        return {url: address, method: first[1]};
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
        return {method: method, url: url.origin + url.pathname};
    }

    function numberLines(field) {
        var gutter = document.createElement("span");
        gutter.setAttribute("aria-hidden", "true");
        gutter.style.cssText = "position:absolute;top:1px;left:1px;width:36px;text-align:right;overflow:hidden;pointer-events:none;z-index:4;white-space:pre;color:#4794bc;font:11px/15px monospace";
        field.style.cssText += ";font:11px/15px monospace;padding:4px 8px 4px 42px;white-space:pre;overflow:auto";
        field.parentNode.appendChild(gutter);
        function update() {
            if (!field.clientHeight) return;
            var first = Math.floor(field.scrollTop / 15);
            var count = Math.ceil(field.clientHeight / 15) + 1;
            var text = field.value || (config.name === "SetHeader" ? field.placeholder : "");
            var lines = [], total = text.split("\n").length;
            for (var i = first + 1; i <= Math.min(total, first + count); ++i) lines.push(i);
            gutter.style.height = field.clientHeight + "px";
            gutter.style.paddingTop = Math.max(0, 4 - field.scrollTop % 15) + "px";
            gutter.textContent = lines.join("\n");
        }
        $(field).on("input change scroll focus", update);
        if (typeof ResizeObserver !== "undefined") new ResizeObserver(update).observe(field);
        update();
    }

    window.setTimeout(function () {
        var root = $("#CpForm" + config.name);
        if (!root.length || root.data("cpEditor")) return;
        root.data("cpEditor", true);
        root.find("textarea#Headers, textarea#Body, textarea#FormFields, textarea#FormBuilder").each(function () {
            if (this.id === "Headers") this.placeholder = config.headerHint;
            if (this.id === "Body") {
                this.placeholder = "";
                // Keep expression mode available without a dedicated 34px row.
                var chooser = $(this).closest(".input-group").find(".dropdown-input-type");
                chooser.css({position:"absolute", right:"1px", top:"1px", width:"auto", zIndex:5});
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
                url.val(parsed.url).trigger("input").trigger("change");
            } catch (_) {
                // Invalid JSON, unsupported command or URL. Keep the form unchanged.
            }
        });
    }, 0);
})
