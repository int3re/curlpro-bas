// Filter the native list in place. Action is still the only saved operation.
(function (name) {
    function category(value) {
        if (/^(sha|hmac-)/.test(value)) return "digest";
        if (/^aes-/.test(value)) return "symmetric";
        if (/^(rsa|ed25519)-/.test(value)) return "asymmetric";
        if (/^(hkdf|pbkdf2)-/.test(value)) return "kdf";
        return "utilities";
    }

    window.setTimeout(function () {
        var root = $("#CpForm" + name);
        if (!root.length || root.data("cpGroups")) return;
        root.data("cpGroups", true);

        var action = root.find("#Action"), buttons = root.find("[data-cp-operation]");
        var variants = root.find('a.variant[data-result="Action"][data-variant]');
        var groups = Object.create(null), last = Object.create(null);
        variants.each(function () {
            var value = this.getAttribute("data-variant");
            var group = category(value);
            groups[value] = group;
            if (!last[group]) last[group] = value;
        });

        function filter(group) {
            variants.each(function () {
                var value = this.getAttribute("data-variant");
                $(this).closest("li").toggle(!group || groups[value] === group);
            });
            buttons.each(function () {
                var id = this.getAttribute("data-cp-operation"), active = group === id;
                this.disabled = !last[id];
                this.setAttribute("aria-pressed", String(active));
                $(this).toggleClass("active", active);
            });
        }
        function reflect() {
            var value = action.val(), group = groups[value];
            if (group) last[group] = value;
            filter(group);
        }
        buttons.on("click", function () {
            var group = this.getAttribute("data-cp-operation");
            // Keep BAS variables, expressions and custom action names intact.
            var literal = root.find('[data-selector-id="Action"]').text().trim() === "string";
            if (last[group] && literal && (!action.val() || groups[action.val()])) {
                action.val(last[group]).trigger("change");
            } else {
                filter(group);
            }
        });
        action.on("change", reflect);
        reflect();
    }, 0);
})
