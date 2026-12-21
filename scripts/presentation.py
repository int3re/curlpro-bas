"""Shared presentation for BAS forms. Only native controls hold project data."""

from pathlib import Path


SECTIONS = (
    ("Main", "Request & response", "Запрос и ответ", "exchange"),
    ("Errors", "Retries", "Ошибки и повторы", "repeat"),
    ("Async", "Background", "В фоне", "clock-o"),
    ("Handlers", "Handlers", "Обработчики", "code"),
    ("Transport", "Connection", "Соединение", "sliders"),
    ("All", "All", "Все", "list"),
)

# The BAS breadcrumb already names the action. Explain its effect or its output.
ICONS = {
    "reset": "refresh", "clearheaders": "eraser", "wsclose": "unlink",
    "wsopen": "plug", "wssend": "paper-plane-o", "wsrecv": "inbox",
    "seterror": "pencil", "error": "exclamation-circle", "waserror": "question-circle",
    "url": "link", "getstatus": "signal", "getheaders": "list", "getheader": "search",
    "content": "file-text-o", "setheader": "list-ul", "client": "exchange",
    "savecookies": "bookmark-o", "restorecookies": "history", "frombrowser": "download",
    "tobrowser": "upload", "proxy": "sitemap",
}


def intro(op, fields, label, help_en, help_ru):
    def tr(en, ru):
        return "<%= " + label(en, ru) + " %>"

    css = Path(__file__).with_name("forms.css").read_text(encoding="utf-8")
    rows = ["<style>" + css + "</style>"]
    if op == "request":
        rows.append('<nav class="cp-navigation" aria-label="' + tr("Request sections", "Разделы запроса") + '" hidden>')
        for key, en, ru, icon in SECTIONS:
            rows.append(f'<button type="button" data-cp-view="{key}" aria-pressed="false">'
                        f'<i class="fa fa-{icon}" aria-hidden="true"></i>{tr(en, ru)}</button>')
        rows.append('</nav>')
    if op in ICONS:
        tone = " cp-effect" if not fields else ""
        rows.append(f'<div class="cp-context{tone}"><i class="fa fa-{ICONS[op]}" aria-hidden="true"></i>'
                    f'<span>{tr(help_en, help_ru)}</span>')
        if "LogOnly" in fields:
            rows.append('<div data-cp-targets hidden role="group" aria-label="' + tr("Output", "Результат") + '">')
            for key, en, ru, icon in [("var", "Variable", "В переменную", "code"),
                                      ("log", "BAS log", "В журнал BAS", "list-alt")]:
                rows.append(f'<button type="button" data-cp-target="{key}" aria-pressed="false">'
                            f'<i class="fa fa-{icon}" aria-hidden="true"></i>{tr(en, ru)}</button>')
            rows.append('</div>')
        rows.append('</div>')
    return rows


def footer(op, label, help_en, help_ru, more, defaults):
    hints = list(more)
    if op not in ICONS:
        hints.insert(0, (help_en, help_ru))
    if not hints and not defaults:
        return []
    rows = ['<div class="cp-footer">']
    if hints:
        rows.append('<details><summary><i class="fa fa-question-circle" aria-hidden="true"></i><%= ' +
                    label("Help", "Справка") + ' %></summary><ul>')
        for en, ru in hints:
            rows.append('<li><%= ' + label(en, ru) + ' %></li>')
        rows.append('</ul></details>')
    if defaults:
        rows.append('<details><summary><i class="fa fa-sliders" aria-hidden="true"></i><%= ' +
                    label("Defaults for new actions", "По умолчанию для новых действий") + ' %></summary>')
        rows.extend(defaults)
        rows.append('</details>')
    rows.append('</div>')
    return rows
