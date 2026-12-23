// Shared by the preview and the BAS block compiler. Preserve the source
// verbatim for native profiles: a JSON round trip could round 64-bit integers.
(function (text, profiles) {
    function object(x) { return x && typeof x === "object" && !Array.isArray(x); }
    if (!text.trim()) return {error:"missing"};
    try {
        function byteLength(s) { return encodeURIComponent(s).replace(/%../g, "x").length; }
        if (text.length > 1048576 || byteLength(text) > 1048576) return {error:"large"};
        var savedPage = /^\s*</.test(text);
        if (savedPage) {
            text = fundataPage(text);
            if (!text) return {error:"fundataPage"};
        }
        var value;
        try {
            value = JSON.parse(text.replace(/^\uFEFF/, ""));
        } catch (e) {
            if (savedPage || !/"httpversion"\s*:/.test(text)) return {error:"invalid"};
            text = fundataTree(text.trim());
            value = JSON.parse(text);
            if (!object(value) || !("httpversion" in value)) return {error:"invalid"};
        }
        if (savedPage && (!object(value) || !("httpversion" in value))) return {error:"fundataPage"};
        if (!object(value)) return {error:"object"};
        if ("httpversion" in value) {
            var result = convertFundata(text, value, profiles);
            if (result.profile && byteLength(JSON.stringify(result.profile)) > 1048576) return {error:"large"};
            if (result.converted) result.input = text;
            return result;
        }
        var profile = value;
        if ("profile" in value) {
            profile = value.profile;
            if (Object.keys(value).some(function (key) { return key !== "profile" && key !== "notes"; }) ||
                (value.notes != null && (!Array.isArray(value.notes) ||
                    value.notes.some(function (note) { return typeof note !== "string"; }))))
                return {error:"format"};
        }
        if (!object(profile)) return {error:"format"};
        if ("http_version" in profile && ((object(profile.tls) && "cipher_suite_ids" in profile.tls) ||
            (object(profile.http2) && "sent_frames" in profile.http2))) return {error:"report"};
        if (!profile.based_on && !object(profile.tls)) return {error:"format"};
        if (profile.based_on && profiles.indexOf(profile.based_on) < 0) return {error:"unknown"};
        if (profile.name != null && (typeof profile.name !== "string" ||
            profile.name.trim() !== profile.name || /^random$/i.test(profile.name) ||
            /[\x00-\x1f\x7f-\x9f\[\]{}]/.test(profile.name) || byteLength(profile.name) > 128))
            return {error:"badname"};
        if (profile.based_on && profile.based_on === profile.name) return {error:"cycle"};
        if (profile.devices != null && (!Array.isArray(profile.devices) || profile.devices.some(function (d) {
            return !object(d) || !d.name || typeof d.name !== "string";
        }))) return {error:"format"};
        return {profile:profile};
    } catch (ignore) { return {error:"invalid"}; }
})
