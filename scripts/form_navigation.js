// Views are local to the open form. BAS saves the original inputs, never the active tab.
(function (name) {
    window.setTimeout(function () {
        var root = document.getElementById("CpForm" + name);
        if (!root || root.hasAttribute("data-cp-ready")) return;
        var action = root.parentNode;
        var log = root.querySelector("#LogOnly");
        if (log) {
            var targets = action.querySelector("[data-cp-targets]");
            if (!targets) return;
            function reflect() {
                targets.querySelectorAll("button").forEach(function (button) {
                    var on = (button.dataset.cpTarget === "log") === log.checked;
                    button.setAttribute("aria-pressed", String(on));
                });
            }
            targets.querySelectorAll("button").forEach(function (button) {
                button.onclick = function () {
                    var enable = button.dataset.cpTarget === "log";
                    if (enable !== log.checked) $(log).prop("checked", enable).trigger("change");
                };
            });
            $(log).on("change", reflect);
            reflect();
            targets.hidden = false;
            root.setAttribute("data-cp-ready", "");
            return;
        }

        var nav = action.querySelector(".cp-navigation");
        if (!nav) return;
        var panes = root.querySelectorAll("[data-cp-pane]");
        var buttons = nav.querySelectorAll("button");
        function show(view) {
            buttons.forEach(function (button) {
                button.setAttribute("aria-pressed", String(button.dataset.cpView === view));
            });
            panes.forEach(function (pane) {
                pane.hidden = view !== "All" && pane.dataset.cpPane !== view;
                if (pane.hidden) return;
                pane.querySelectorAll(".toolbox-section-heading:not(.is-open) input[type=checkbox]").forEach(function (toggle) {
                    toggle.click();
                });
            });
        }
        buttons.forEach(function (button) {
            button.onclick = function () { show(button.dataset.cpView); };
        });
        // Mark non-default settings without copying form values into captions.
        panes.forEach(function (pane) {
            var key = pane.dataset.cpPane;
            if (key === "Main") return;
            var button = nav.querySelector('[data-cp-view="' + key + '"]');
            var fields = pane.querySelectorAll("[data-preserve-id] input, [data-preserve-id] textarea");
            function refresh() {
                var changed = Array.prototype.some.call(fields, function (field) {
                    if (/WindowHeight(_number)?$/.test(field.id)) return false;
                    if (field.type === "checkbox") return field.checked !== field.defaultChecked;
                    return field.value !== field.defaultValue;
                });
                button.classList.toggle("cp-changed", changed);
            }
            $(fields).on("change input", refresh);
            refresh();
        });
        nav.hidden = false;
        show(root.querySelector("#WaitAsync").checked ? "Async" : "Main");
        root.setAttribute("data-cp-ready", "");
    }, 0);
})
