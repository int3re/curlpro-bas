"""Build CurlPro forms with native BAS toolbox sections and visibility triggers."""

import json
from pathlib import Path


REQUEST_OUTPUTS = {"Content": "GetContent", "Status": "GetStatus", "HeadersJson": "GetHeaders"}
INLINE = set("""
    Http3 Http1 UseProxy Follow UseCookies UseHeaders UseGlobalCallbacks
    ContentNotEmpty ContentAsJson CheckResponseCode NotContainsCode CheckResponseBody
    NotContainsBodyText CheckResponseHeaders NotContainsHeadersText Fail Rollback
    LogRetryErrors EnableDelay LogAddThreadSuccess LogAddThreadError
    UsePreset CustomPresetEnabled DebugModeInput DebugModeResult
""".split())
CHECKS = set(REQUEST_OUTPUTS.values()) | INLINE | set("""
    ParseJson ParseAsJson CheckMatch GetAllRedirectHeaders DelayPow AsyncMode WaitAsync
    ExecuteCallback DefaultHeaders DebugMode DebugOnlyErrors DebugIgnoreConnectionErrors
    DebugToLog UseKeepAlive SetClientIndex WsSendFailOnError
""".split())
NUMBERS = {
    "ConnectTimeout": 3600, "ResponseTimeout": 3600, "Attempts": 10, "RetryDelay": 60000,
    "ContentLengthLimit": 64 * 1024 * 1024, "DebugCharLimit": 4096,
    "KeyLength": 4096, "Iterations": 2000000, "RandomSize": 4096,
}
PAIRS = {"Method", "Url", "ConnectTimeout", "ResponseTimeout", "Attempts", "ActionName"}
VISIBLE = {
    **REQUEST_OUTPUTS,
    "ContentNotEmpty": "GetContent", "ContentAsJson": "GetContent",
    "Charset": "GetContent", "ContentLengthLimit": "GetContent",
    "GetAllRedirectHeaders": "GetHeaders",
    "CheckResponseCode": "CheckMatch", "NotContainsCode": "CheckResponseCode",
    "InputValidCodes": "CheckResponseCode", "CheckResponseBody": "CheckMatch",
    "NotContainsBodyText": "CheckResponseBody", "Match": "CheckResponseBody",
    "CheckResponseHeaders": "CheckMatch", "NotContainsHeadersText": "CheckResponseHeaders",
    "InputValidHeaders": "CheckResponseHeaders", "RetryDelay": "EnableDelay",
    "DelayPow": "EnableDelay", "LogAddThreadSuccess": "AsyncMode", "LogAddThreadError": "AsyncMode",
    "ResultThreadId": "AsyncMode", "ThreadList": "AsyncMode", "WaitId": "WaitAsync",
    "Code": "ExecuteCallback", "Profile": "UsePreset", "CustomPreset": "CustomPresetEnabled",
    "DebugModeInput": "DebugMode", "DebugModeResult": "DebugMode", "DebugOnlyErrors": "DebugMode",
    "DebugIgnoreConnectionErrors": "DebugMode", "DebugCharLimit": "DebugMode",
    "DebugToLog": "DebugMode", "DebugFilePath": "DebugMode", "Index": "SetClientIndex",
}
SECTIONS = {
    "configure": [
        ("Session", "Connection settings", "Настройки соединения", "Proxy Timeout ConnectTimeout"),
        ("Extra", "Advanced", "Дополнительно", "Redirects MaxRedirects Limit DefaultHeaders"),
    ],
    "settings": [
        ("Cert", "Client certificates (mTLS)", "Настройка клиентских сертификатов (mTLS)", "ClientCert ClientKey CACert"),
        ("Persistent", "Create or switch to a persistent profile", "Создать или переключиться на постоянный профиль", "ProfileFilePath"),
        ("Dns", "DNS settings", "Настройки DNS", "PreferredDNS DNSOverHTTPS IPVersion"),
        ("Debug", "Debugging", "Отладка", "DebugMode DebugModeInput DebugModeResult DebugOnlyErrors DebugIgnoreConnectionErrors DebugCharLimit DebugToLog DebugFilePath"),
        ("Options", "Other options", "Другие опции", "UseKeepAlive Redirects MaxRedirects Limit Proxy Timeout ConnectTimeout GlobalBefore GlobalAfter GlobalError"),
    ],
    "setheader": [("Single", "Single header", "Один заголовок", "Name Value")],
    "getheader": [("Index", "Value index", "Номер значения", "HeaderId")],
    "crypt": [
        ("Secret", "Key and signature", "Ключ и подпись", "Key KeyEncoding Signature"),
        ("Kdf", "Key derivation", "Формирование ключа", "Salt Info KeyLength Iterations"),
        ("Random", "Random data", "Случайные данные", "RandomSize Alphabet"),
        ("Keys", "Generated key pair", "Созданная пара ключей", "PublicKey PrivateKey"),
    ],
    "wsopen": [("Extra", "Connection options", "Параметры подключения", "Timeout WsOk Error")],
    "wssend": [("Extra", "Send options", "Параметры отправки", "Timeout WsOk Error")],
    "wsrecv": [("Extra", "Frame details", "Параметры фрейма", "WsOk Binary Error")],
    "restorecookies": [("Extra", "Restore mode", "Режим загрузки", "Mode")],
    "updates": [("Details", "Version and link", "Версия и ссылка", "Latest Link")],
}

BODY_MODES = [
    ("raw", "Body", "Request data", "Данные запроса"),
    ("pairs", "FormFields", "Request data builder", "Конструктор данных запроса"),
    ("advanced", "FormBuilder", "Request data builder (CurlPro)", "Конструктор данных запроса (CurlPro)"),
]
OPERATIONS = [
    ("digest", "Digest", "Хеширование"),
    ("symmetric", "Symmetric", "Симметричные"),
    ("asymmetric", "Asymmetric", "Асимметричные"),
    ("kdf", "KDF", "KDF"),
    ("utilities", "Utilities", "Утилиты"),
]
ROW = '<div style="display:flex;clear:both;flex-wrap:wrap;gap:4px 18px;margin:6px 15px">'


def form_script(filename, options):
    source = Path(__file__).with_name(filename).read_text(encoding="utf-8")
    return ("<% if (typeof document !== 'undefined' && typeof window !== 'undefined') {\n"
            + source + "(" + options + ");\n} %>")


def arrange(name, op, fields, label):
    rows = [f'<div class="clearfix" id="CpForm{name}">']
    remaining = fields.copy()

    def place(keys):
        for key in keys.split():
            if key not in remaining:
                continue
            field = remaining.pop(key)
            # BAS checkbox_inline ignores visible_if_checked, unlike checkbox.
            if key in INLINE and VISIBLE.get(key) in fields:
                field = f'<span data-visible-if-checked="{VISIBLE[key]}">{field}</span>'
            rows.append(field)

    def begin(section, en, ru, opened=False):
        options = 'id:"Cp' + section + '",name:' + label(en, ru) + ',description:""'
        renderer = "_.template($('#block_start').html())({" + options + "})"
        if opened:
            # Match the expanded state of BAS ToggleToolboxSection, including its accessibility state.
            renderer += (".replace('display:none;width: 100vw','display:table-cell;width: 100vw')"
                         ".replace('fa-caret-right','fa-caret-down')"
                         ".replace('toolbox-section-heading','toolbox-section-heading is-open')"
                         """.replace('aria-expanded="false"','aria-expanded="true"')""")
        if section == "Request":
            title = label("Ctrl+V in URL · cURL, fetch or HTTP", "Ctrl+V в URL · cURL, fetch или HTTP")
            hint = label("Only the method, host and path. No credentials, query, headers or body. Relative HTTP paths use HTTPS.",
                         "Вставляются только метод, сервер и путь. Без логина, пароля, параметров, заголовков и тела. Для относительных путей используется HTTPS.")
            renderer += (""".replace('</label>', '<small class="pull-right" title="' + _.escape("""
                         + hint + """) + '">' + _.escape(""" + title
                         + """) + ' <i class="fa fa-question-circle"></i></small></label>')""")
        rows.append("<%= " + renderer + " %>")

    def end():
        rows.append("<%= _.template($('#block_end').html())() %>")

    def pair(left, right, width=6):
        rows.append(f'<div class="row" style="clear:both;margin:0 0 5px"><div class="col-xs-{width}">')
        place(left)
        rows.append(f'</div><div class="col-xs-{12-width}">')
        place(right)
        rows.append('</div></div>')

    def flags(keys):
        if any(k in remaining for k in keys.split()):
            rows.append(ROW)
            place(keys)
            rows.append('</div>')

    def body():
        if "BodyMode" not in fields:
            place("Body ContentType")
            return
        # The BAS constructor is the sole saved value. The three radios are a view of it.
        rows.append('<div hidden>')
        place("BodyMode")
        rows.append('</div>')
        rows.append(ROW)
        for mode, _, en, ru in BODY_MODES:
            chosen = ' checked' if mode == "raw" else ""
            rows.append(f'<span class="nice-form-group"><input type="radio" name="CpBodyMode" '
                        f'id="CpBody{mode}" value="{mode}" data-visibility-trigger="CpBody{mode}"{chosen}>'
                        f'<label for="CpBody{mode}"><%= {label(en, ru)} %></label></span>')
        rows.append('</div>')
        for mode, key, _, _ in BODY_MODES:
            rows.append(f'<span data-visible-if-checked="CpBody{mode}">')
            place(key)
            rows.append('</span>')
        place("ContentType")

    if op == "request":
        begin("Request", "Request", "Запрос", True)
        flags("Http3 Http1 UseProxy Follow")
        flags("UseCookies UseHeaders UseGlobalCallbacks")
        pair("Method", "Url", 4)
        paste_error = label("Check the URL, method and command format. Use a literal URL and JSON options for fetch.",
                            "Проверьте URL, метод и формат команды. Для fetch укажите URL строкой и параметры в JSON.")
        rows.append(f'<div class="text-danger col-xs-12" data-cp-paste-error role="status" hidden><%= {paste_error} %></div>')
        place("Headers")
        body()
        pair("ConnectTimeout", "ResponseTimeout")
        place("FilePath")
        end()
        begin("Save", "Response", "Ответ", True)
        place("GetStatus Status GetContent")
        flags("ContentNotEmpty ContentAsJson")
        place("Content Charset ContentLengthLimit GetHeaders GetAllRedirectHeaders HeadersJson CheckMatch")
        rows.append('<span data-visible-if-checked="CheckMatch">')
        flags("CheckResponseCode NotContainsCode")
        place("InputValidCodes")
        flags("CheckResponseBody NotContainsBodyText")
        place("Match")
        flags("CheckResponseHeaders NotContainsHeadersText")
        place("InputValidHeaders")
        rows.append('</span>')
        end()
        begin("Errors", "Error", "Ошибка", True)
        flags("Fail Rollback")
        pair("Attempts", "ActionName", 5)
        flags("LogRetryErrors EnableDelay")
        place("DelayPow RetryDelay")
        end()
        begin("Handlers", "Request handlers", "Обработчики запроса")
        place("BeforeRequestFunctionName AfterRequestFunctionName RequestFunctionName FunctionName")
        end()
        begin("Async", "Asynchronous call", "Асинхронный вызов")
        place("AsyncMode")
        flags("LogAddThreadSuccess LogAddThreadError")
        place("ResultThreadId ThreadList WaitAsync WaitId")
        end()
        begin("Script", "JavaScript", "JavaScript")
        place("ExecuteCallback Code")
        end()
        if remaining:
            begin("Details", "Other options", "Другие опции")
            place("Protocol Encoding FinalUrl Proto Error")
            end()
    if op == "settings":
        flags("UsePreset CustomPresetEnabled")
        place("DefaultHeaders Profile CustomPreset")
    if op == "content":
        place("ParseJson Content Charset")
    if op == "client":
        place("SetClientIndex Index Client")
    if op == "savecookies":
        place("ParseAsJson Snapshot Saved")
    if op == "crypt":
        rows.append('<div role="group" style="display:flex;flex-wrap:wrap;gap:4px;margin:5px 15px 9px">')
        for group, en, ru in OPERATIONS:
            rows.append(f'<button type="button" class="btn btn-default btn-sm" aria-pressed="false" '
                        f'data-cp-operation="{group}"><%= {label(en, ru)} %></button>')
        rows.append('</div>')
        place("Action Body InputEncoding OutputEncoding")

    groups = SECTIONS.get(op, [])
    grouped = {key for *_, keys in groups for key in keys.split()}
    place(" ".join(k for k in remaining if k not in grouped and k not in ("SelectedProfile", "Result")))
    for section, en, ru, keys in groups:
        if not any(k in remaining for k in keys.split()):
            continue
        begin(section, en, ru)
        if section == "Debug":
            place("DebugMode")
            flags("DebugModeInput DebugModeResult")
        place(keys)
        end()
    place("SelectedProfile Result")
    if remaining:
        raise ValueError(f"{name} has unplaced controls {remaining.keys()}")
    rows.append('</div>')
    if "Headers" in fields:
        hint = label("Headers, one per line", "Заголовки, по одному в строке")
        example = json.dumps("\nAccept: application/json\nAccept-Language: en")
        rows.append(form_script("form_editor.js", "{name:" + json.dumps(name) + ",headerHint:" + hint + "+" + example + "}"))
    if op == "crypt":
        rows.append(form_script("form_groups.js", json.dumps(name)))
    return rows


def preferences(name, fields, label):
    """Provide safe per-action defaults. Persist control values only from explicit lists."""
    checks = sorted(CHECKS.intersection(fields))
    numbers = {key: limit for key, limit in NUMBERS.items() if key in fields}
    variables = [key for key, widget in fields.items() if "#variable_constructor" in widget]
    choices = {"BodyMode", "Protocol", "Encoding", "Charset", "InputEncoding", "OutputEncoding",
               "KeyEncoding", "ProxyType", "Method", "ContentType", "Mode", "IPVersion", "Profile",
               "Action", "Redirects"}
    allowed = sorted(choices.intersection(fields))
    if not (checks or numbers or variables or allowed):
        return []

    options = dict(name=name, checks=checks, numbers=numbers, variables=variables, choices=allowed)
    rows = [f'<div id="CpDefaults{name}" style="display:flex;flex-wrap:wrap;clear:both;gap:5px 16px;margin:4px 5px 15px">']
    for action, en, ru, hint_en, hint_ru in [
        ("save", "Save as default settings", "Сохранить как настройки по умолчанию",
         "Reuse switches, limits, supported choices and output variable names for new actions. No request data or credentials are stored.",
         "Для новых действий сохраняются флажки, лимиты, допустимые варианты и имена выходных переменных. Данные запроса и пароли не сохраняются."),
        ("reset", "Restore default settings", "Восстановить настройки по умолчанию",
         "Clear saved defaults and restore these controls to their initial values.",
         "Удалить сохранённые настройки и вернуть исходные значения этих полей."),
    ]:
        rows.append(f'<span class="nice-form-group" title="<%= {label(hint_en, hint_ru)} %>">'
                    f'<input type="radio" id="CpDefaults_{action}" name="CpDefaults" value="{action}">'
                    f'<label for="CpDefaults_{action}"><%= {label(en, ru)} %></label>'
                    ' <i class="fa fa-question-circle" aria-hidden="true"></i></span>')
    for status, en, ru in [
        ("save", "Defaults saved", "Настройки сохранены"),
        ("reset", "Defaults restored", "Настройки восстановлены"),
        ("error", "Local settings unavailable", "Локальные настройки недоступны"),
    ]:
        rows.append(f'<span role="status" data-cp-status="{status}" hidden><%= {label(en, ru)} %></span>')
    rows.append('</div>')
    rows.append(form_script("form_preferences.js", json.dumps(options, separators=(",", ":"))))
    return rows
