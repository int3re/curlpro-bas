// Filter the native list in place so BAS keeps its selection and variable handling.
(function (name) {
    window.setTimeout(function () {
        var root = $("#CpForm" + name);
        var profile = root.find("#Profile");
        var choices = root.find('a.variant[data-result="Profile"][data-variant]');
        if (!choices.length || profile.data("cpFilter")) return;
        profile.data("cpFilter", true);
        var names = choices.map(function () { return this.getAttribute("data-variant"); }).get();
        function filter() {
            var value = profile.val().trim().toLowerCase();
            var literal = root.find('[data-selector-id="Profile"]').text().trim() === "string";
            var words = literal && names.indexOf(value) < 0 ? value.split(/\s+/) : [];
            choices.each(function (i) {
                var match = words.every(function (word) { return names[i].indexOf(word) >= 0; });
                $(this).parent().toggle(match);
            });
        }
        profile.on("input change focus", filter);
    }, 0);
})
