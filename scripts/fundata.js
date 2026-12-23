// Offline conversion of the flat Fundata export. Both BAS forms and the
// standalone page use this function. Never treat input as BAS expressions.
// Read the inert data attribute from the saved page, never mount its DOM.
function fundataPage(text) {
    var tag = /<div\b[^<>]*\sid=["']presetOutput["'][^<>]*>/gi;
    var match = tag.exec(text);
    if (!match || tag.exec(text)) return "";
    var raw = /\sdata-raw=(?:"([^"]*)"|'([^']*)')/i.exec(match[0]);
    if (!raw) return "";
    var entities = {quot:'"', apos:"'", amp:"&", lt:"<", gt:">"};
    return (raw[1] || raw[2] || "").replace(/&(quot|apos|amp|lt|gt|#\d+|#x[\da-fA-F]+);/g, function (_, code) {
        return code[0] === "#" ? String.fromCodePoint(Number("0" + code.slice(1))) : entities[code];
    });
}

// Selecting the rendered tree in section 05 also copies its array indices.
// Strip only consecutive indices outside strings. Leave ordinary JSON alone.
function fundataTree(text) {
    var index = -1;
    return text.replace(/"(?:[^"\\]|\\.)*"|\[|\]|\d+\s*:(?=\s*")/g, function (token) {
        if (token === "[") index = 0;
        else if (token === "]") index = -1;
        else if (index >= 0 && token[0] !== '"') {
            if (parseInt(token, 10) !== index++) throw new Error("index");
            return "";
        }
        return token;
    });
}

function convertFundata(text, data, profiles) {
    var dynamic = 0;
    var tokens = {
        "#random-memory#":["device-memory","sec-ch-device-memory"],
        "#random-dpr#":["dpr","sec-ch-dpr"],
        "#random-viewport-width#":["viewport-width","sec-ch-viewport-width"],
        "#random-viewport-height#":["viewport-height","sec-ch-viewport-height"],
        "#random-downlink#":["downlink"], "#random-ect#":["ect"], "#random-rtt#":["rtt"]
    };
    function list(value) { return Array.isArray(value) && value.length <= 256; }
    function uint(n, min, max) {
        return typeof n === "number" && Math.floor(n) === n && n >= min && n <= max;
    }
    function bit(n) { return typeof n === "boolean" || n === 0 || n === 1; }

    // The flat export and its one nested object have disjoint keys. Reject
    // mixed formats, extra data and duplicates hidden by JSON.parse.
    function validFields() {
        var fields = ("httpversion http_headers client_hints sec_fetch_mode_header_order split_cookies " +
            "http2_pseudo_headers_order http2_settings http2_window_update http2_no_priority " +
            "http2_stream_weight http2_stream_exclusive").split(" ");
        // Full TLS configuration is passed to the core without substitutions.
        var metadata = ("ssl_version ssl_version_max ciphers curves sig_hash_algs ech alpn alps " +
            "tls_use_new_alps_codepoint cert_compression tls_grease tls_renegotiation_info " +
            "tls_status_request tls_session_ticket tls_no_session_tiket_reuse tls_no_session_ticket_reuse " +
            "tls_permute_extensions tls_signed_cert_timestamps tls_extended_master_secret " +
            "tls_extension_order tls_key_shares_limit tls_trust_anchors_hex_data " +
            "tls_permute_trust_anchors ja4_hash http2_hash").split(" ");
        if (Object.keys(data).some(function (key) {
            return fields.indexOf(key) < 0 && (metadata.indexOf(key) < 0 || typeof data[key] === "object");
        })) return false;
        var seen = Object.create(null), token = /"(?:[^"\\]|\\.)*"(\s*:)?/g, match;
        while ((match = token.exec(text))) {
            if (!match[1]) continue;
            var key = JSON.parse(match[0].slice(0, -match[1].length)).toLowerCase();
            if (seen[key]) return false;
            seen[key] = true;
        }
        return true;
    }
    function readHTTP2() {
        var pseudo = data.http2_pseudo_headers_order, settings = data.http2_settings;
        var names = {m:":method", a:":authority", s:":scheme", p:":path"};
        if (typeof pseudo !== "string" || pseudo.length !== 4 || pseudo.split("").sort().join("") !== "amps" ||
            typeof settings !== "string" || !settings || settings.length > 4096 ||
            !uint(data.http2_window_update, 1, 2147483647) ||
            !bit(data.http2_no_priority) ||
            ((!data.http2_no_priority || data.http2_stream_exclusive != null) && !bit(data.http2_stream_exclusive)) ||
            ((!data.http2_no_priority || data.http2_stream_weight != null) &&
                !uint(data.http2_stream_weight, data.http2_no_priority ? 0 : 1, 256)) ||
            typeof data.split_cookies !== "boolean") return null;
        var pairs = settings.split(";"), seen = Object.create(null), out = [];
        for (var i = 0; i < pairs.length; i++) {
            var pair = /^(\d+):(\d+)$/.exec(pairs[i].trim());
            if (!pair) return null;
            var id = Number(pair[1]), value = Number(pair[2]);
            if (seen[id] || !uint(id, 1, 65535) || !uint(value, 0, 4294967295) ||
                ((id === 2 || id === 8 || id === 9) && value > 1) ||
                (id === 4 && value > 2147483647) ||
                (id === 5 && !uint(value, 16384, 16777215))) return null;
            seen[id] = true;
            out.push({id:id, value:value});
        }
        var result = {
            settings:out, connection_window_update:data.http2_window_update,
            pseudo_order:pseudo.split("").map(function (letter) { return names[letter]; }),
            stream_weight:data.http2_no_priority ? 0 : data.http2_stream_weight,
            stream_exclusive:!data.http2_no_priority && !!data.http2_stream_exclusive,
            disable_cookie_split:!data.split_cookies
        };
        // A fixed weight must also override the parent's per-urgency weights.
        if (result.stream_weight) result.stream_weight_urgency = Array(8).fill(result.stream_weight);
        return result;
    }

    var ordinary = "user-agent accept accept-encoding accept-language accept-charset cache-control " +
        "connection content-type pragma priority upgrade-insecure-requests dnt sec-gpc";
    var hints = "device-memory dpr viewport-width viewport-height rtt downlink ect save-data";
    var slots = "host content-length origin referer cookie if-none-match if-modified-since";
    function allowed(key, hintOnly, slot) {
        if (!/^[a-z0-9-]+$/.test(key)) return false;
        if (/^sec-ch-.+/.test(key) || hints.split(" ").indexOf(key) >= 0) return true;
        return !hintOnly && (/^sec-fetch-.+/.test(key) || ordinary.split(" ").indexOf(key) >= 0 ||
            (slot && slots.split(" ").indexOf(key) >= 0));
    }
    function headers(lines, hintOnly) {
        if (!list(lines)) return null;
        var result = Object.create(null), seen = Object.create(null);
        for (var i = 0; i < lines.length; i++) {
            var line = lines[i];
            if (typeof line !== "string" || !line || line.length > 16384 ||
                /[\x00-\x1f\x7f-\x9f\u2028\u2029]/.test(line)) return null;
            var pos = line.indexOf(":");
            if (pos < 1) return null;
            var key = line.slice(0, pos).toLowerCase(), value = line.slice(pos + 1).trim();
            if (!allowed(key, hintOnly, false) || seen[key] || !value) return null;
            seen[key] = true;
            if (hintOnly && /^#random-[a-z0-9-]+#$/.test(value)) {
                if (!tokens[value] || tokens[value].indexOf(key) < 0) return null;
                dynamic++;
                result[key] = value;
                continue;
            }
            if (/#(?:random-|custom#)|\[\[|\{\{/.test(value)) return null;
            result[key] = value;
        }
        return result;
    }

    // Cookie is permitted only as an empty position in the order. The
    // connection header belongs exclusively to the HTTP/1.1 template.
    function order(names, fetch, defaults) {
        if (!list(names) || !names.length) return null;
        var seen = Object.create(null), pairs = [], h1 = ["Host"], anchor = "";
        for (var i = 0; i < names.length; i++) {
            var name = names[i];
            if (typeof name !== "string") return null;
            var key = name.toLowerCase();
            if (seen[key]) return null;
            seen[key] = true;
            if (key === "#custom#" && fetch && typeof names[i+1] === "string") {
                anchor = names[i+1].toLowerCase();
                if (anchor === "host" || anchor === "connection") return null;
                continue;
            }
            if (!allowed(key, false, true)) return null;
            if (key === "host") continue;
            h1.push(name);
            if (key !== "connection") pairs.push({key:key, value:key === "user-agent" ? "" : defaults[key] || ""});
        }
        if (!seen["user-agent"] || Object.keys(defaults).some(function (key) { return !seen[key]; })) return null;
        return {http1_order:h1, order:pairs, custom_anchor:anchor};
    }

    var orders = data.sec_fetch_mode_header_order;
    if (!validFields() || !orders || typeof orders !== "object" ||
        Object.keys(orders).length !== 2 ||
        (data.httpversion !== "2" && data.httpversion !== "1.1"))
        return {error:"fundataFormat"};
    if (["1.2","1.3"].indexOf(data.ssl_version) < 0 ||
        ["1.2","1.3"].indexOf(data.ssl_version_max) < 0 ||
        data.ssl_version > data.ssl_version_max ||
        ["ciphers","curves","sig_hash_algs"].some(function(k) {return typeof data[k] !== "string" || !data[k].trim();}) ||
        ["alpn","alps","tls_use_new_alps_codepoint","tls_grease","tls_renegotiation_info","tls_status_request",
         "tls_session_ticket","tls_no_session_tiket_reuse","tls_no_session_ticket_reuse","tls_permute_extensions",
         "tls_signed_cert_timestamps","tls_extended_master_secret","tls_permute_trust_anchors"].some(function(k) {
            return data[k] != null && typeof data[k] !== "boolean";
         }) ||
        (data.ech != null && ["","false","off","grease","attempt","true","hard"].indexOf(data.ech) < 0) ||
        (data.tls_trust_anchors_hex_data && !/^(?:[\da-fA-F]{2})+$/.test(data.tls_trust_anchors_hex_data)) ||
        (data.alps && (!data.alpn || data.httpversion !== "2")) ||
        (data.ssl_version_max === "1.3" && !uint(data.tls_key_shares_limit, data.tls_grease ? 2 : 1, 256)))
        return {error:"fundataTLS"};
    var http2 = data.httpversion === "2" ? readHTTP2() : {};
    if (!http2) return {error:"fundataH2"};
    var nav = headers(data.http_headers, false), values = headers(data.client_hints, true);
    if (!nav || !values || (nav.connection && !/^keep-alive$/i.test(nav.connection)))
        return {error:"fundataHeaders"};
    var ua = nav["user-agent"] || "", version = /\b(Chrome|Firefox|Edg|Version)\/(\d{1,3})\./.exec(ua);
    if (!ua) return {error:"fundataHeaders"};
    var stem = "fundata-browser";
    if (version) {
        var family = {Version:"safari",Edg:"edge"}[version[1]] || version[1].toLowerCase();
        var system = /Android/.test(ua) ? "android" : /iPhone/.test(ua) ? "ios" :
            /Macintosh/.test(ua) ? "macos" : /Linux/.test(ua) ? "linux" : "windows";
        stem = family + "-" + version[2] + "-" + system + "-fundata";
    }

    var navigation = order(orders.navigate, false, nav);
    // The export gives the order for fetch, but only navigation values.
    // Keep the Chrome fetch defaults separate from navigation headers.
    var fetch = order(orders.other, true, {
        accept:"*/*", "sec-fetch-site":"same-origin", "sec-fetch-mode":"cors", "sec-fetch-dest":"empty"
    });
    if (!navigation || !fetch) return {error:"fundataHeaders"};
    function template(item) { return {key:item.key, value:""}; }
    var profile = {
        name:stem, devices:[],
        http2:http2,
        http1:{order:navigation.http1_order, connection:nav.connection || "keep-alive"},
        headers:{user_agent:ua, order:navigation.order},
        fetch:fetch,
        client_hints:{values:values, order:navigation.order.map(template), fetch_order:fetch.order.map(template)}
    };
    // This object is a preview only. The original complete export goes to
    // ImportPreset in the core, which validates and builds the TLS description.
    var ml = data.sig_hash_algs.split(",").map(function (v) { return v.trim().toLowerCase(); })
        .filter(function (v) { return /^mldsa(44|65|87)$/.test(v); })
        .map(function (v) { return v.slice(5); });
    return {profile:profile, converted:true, dynamic:dynamic, ech:data.ech || "off", ml:ml};
}
