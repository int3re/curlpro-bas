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
                // Open a secondary tab's main section on first use. Never
                // expand nested URL/JSON editors or undo a user's collapse.
                if (pane.dataset.cpPane !== "Main" && !pane.dataset.cpVisited) {
                    pane.dataset.cpVisited = "1";
                    pane.querySelectorAll(".toolbox-section-heading:not(.is-open) input[type=checkbox]").forEach(function (toggle) {
                        toggle.click();
                    });
                }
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
        // Make saved rules discoverable while keeping a new request short.
        [["RequestHeaders","Headers"], ["SaveFile","FilePath"],
         ["Query","QueryPairs DropEmpty SortQuery RawQuery PreviewOnly"],
         ["Json","PathQuery Expected Schema MaxElapsed MaxElapsed_number"]].forEach(function (entry) {
            var toggle=root.querySelector("#Cp"+entry[0]+"Check");
            if (!toggle) return;
            var header=toggle.closest(".toolbox-section-heading");
            var fields=entry[1].split(" ").map(function(key){return root.querySelector("#"+key);}).filter(Boolean);
            var selector=root.querySelector('[data-selector-id="MaxElapsed"]');
            function mark() {
                var numeric=selector && selector.textContent.trim()==="int";
                var active=fields.some(function(f){
                    if (f.type==="checkbox") return f.checked;
                    if (f.id==="MaxElapsed_number") return numeric && Number(f.value)>0;
                    if (f.id==="MaxElapsed") return !numeric && !!f.value.trim() && f.value.trim()!=="0";
                    return !!f.value.trim();
                });
                header.classList.toggle("cp-configured",active);
                return active;
            }
            $(fields).on("input change",mark);
            function reveal() {
                if (!mark()) return false;
                if (!header.classList.contains("is-open")) toggle.click();
                return true;
            }
            // BAS may restore fields after the template timer has fired.
            if (!reveal()) window.setTimeout(reveal, 150);
        });
        show(root.querySelector("#WaitAsync").checked ? "Async" : "Main");
        root.setAttribute("data-cp-ready", "");
    }, 0);
})
