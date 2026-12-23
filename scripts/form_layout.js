// BAS 31.3 uses Chromium 79. Mark native wrappers after their inputs exist.
(function (name) {
    window.setTimeout(function () {
        var root = document.getElementById("CpForm" + name);
        if (!root) return;
        root.querySelectorAll(".input-group").forEach(function (group) {
            if (group.classList.contains("input-group-multiline") &&
                group.querySelector(".dropdown-input-type") && !group.querySelector(".cp-lined")) {
                group.classList.add("cp-inline-editor");
            }
            var label = group.querySelector(".input-description");
            if (!label) return;
            var caption = label.textContent.trim();
            group.querySelectorAll("input[placeholder]").forEach(function (input) {
                if (caption && caption === input.placeholder.trim()) input.classList.add("cp-labelled");
            });
        });
    }, 0);
})
