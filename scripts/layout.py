"""Build CurlPro forms with native BAS toolbox sections and visibility triggers."""

import json
from pathlib import Path

from builder_layout import builder_script
from crypto_layout import crypto_fields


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
    ExecuteCallback DefaultHeaders UseChromeHints DebugMode DebugOnlyErrors DebugIgnoreConnectionErrors
    DebugToLog UseKeepAlive SetClientIndex WsSendFailOnError
""".split())
NUMBERS = {
    "ConnectTimeout": 3600, "ResponseTimeout": 3600, "Attempts": 10, "RetryDelay": 60000,
    "ContentLengthLimit": 64 * 1024 * 1024, "DebugCharLimit": 4096,
    "KeyLength": 4096, "Iterations": 2000000, "RandomSize": 4096,
    "DigestLength": 4096, "RandomMin": 9007199254740991, "RandomMax": 9007199254740991,
    "ScryptN": 131072, "ScryptR": 32, "ScryptP": 16, "ScryptMaxMemory": 256,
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
ROW = '<div style="display:flex;clear:both;flex-wrap:wrap;gap:4px 0;margin:5px 0">'
RADIO = ('class="nice-form-group" style="--nf-input-size:14px;--nf-input-focus-border-color:#909090;'
         '--nf-input-border-color:#909090;display:flex;align-items:center;margin:5px 0;gap:1px"')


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
        percent = {4: 31, 5: 38, 6: 50}[width]
        rows.append(f'<div class="row" style="clear:both;margin:0 0 5px"><div class="col-xs-{width}" style="width:{percent}%">')
        place(left)
        rows.append(f'</div><div class="col-xs-{12-width}" style="width:{100-percent}%">')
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
        rows.append('<div style="display:flex;clear:both;flex-wrap:wrap;gap:4px 18px;margin:10px 15px">')
        for mode, _, en, ru in BODY_MODES:
            chosen = ' checked' if mode == "raw" else ""
            rows.append(f'<span {RADIO}><input type="radio" name="CpBodyMode" '
                        f'id="CpBody{mode}" value="{mode}" data-visibility-trigger="CpBody{mode}"{chosen}>'
                        f'<label for="CpBody{mode}" style="white-space:nowrap"><%= {label(en, ru)} %></label>'
                        f' <i class="fa fa-question-circle help-input" style="margin-left:4px" title="<%= {label(en, ru)} %>"></i></span>')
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
        rows.append('<div class="clearfix" style="margin-left:10px" data-visible-if-checked="UsePreset">')
        place("DefaultHeaders UseChromeHints")
        rows.append('</div>')
        place("Profile CustomPreset")
    if op == "content":
        place("ParseJson Content Charset")
    if op == "client":
        place("SetClientIndex Index Client")
    if op == "savecookies":
        place("ParseAsJson Snapshot Saved")
    if op == "crypt":
        rows.extend(crypto_fields(remaining, label))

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
        if op == "setheader":
            headers = ("User-Agent Accept Sec-Fetch-Site Sec-Fetch-Mode Sec-Fetch-User "
                       "Sec-Fetch-Dest Referer Accept-Encoding Accept-Language")
            hint = json.dumps("\n".join(key + ":" for key in headers.split()))
        else:
            hint = label("Headers, for example", "Заголовки, например") + "+" + json.dumps(
                ":\nUser-Agent: Mozilla/5.0 Gecko/20100101 Firefox/57.0\nReferer: https://google.com")
        rows.append(form_script("form_editor.js", "{name:" + json.dumps(name) + ",headerHint:" + hint + "}"))
    if "Profile" in fields:
        rows.append(form_script("form_profiles.js", json.dumps(name)))
    if op == "crypt":
        rows.append(form_script("form_groups.js", json.dumps(name)))
    if "FormBuilder" in fields:
        rows.append(builder_script(name, label, form_script))
    return rows


def preferences(name, fields, label):
    """Provide safe per-action defaults. Persist control values only from explicit lists."""
    checks = sorted(CHECKS.intersection(fields))
    numbers = {key: limit for key, limit in NUMBERS.items() if key in fields}
    variables = [key for key, widget in fields.items() if "#variable_constructor" in widget]
    choices = {"BodyMode", "Protocol", "Encoding", "Charset", "InputEncoding", "OutputEncoding",
               "KeyEncoding", "ProxyType", "Method", "ContentType", "Mode", "IPVersion", "Profile",
               "Action", "Redirects", "HashAlgorithm", "SignatureEncoding", "KeyFormat",
               "UUIDNamespace", "SaltEncoding", "InfoEncoding"}
    allowed = sorted(choices.intersection(fields))
    editors = [key for key, widget in fields.items() if "use_textarea:true" in widget]
    if not (checks or numbers or variables or allowed or editors):
        return []

    options = dict(name=name, checks=checks, numbers=numbers, variables=variables, choices=allowed, editors=editors)
    rows = [f'<div id="CpDefaults{name}" style="display:flex;flex-wrap:wrap;clear:both;gap:5px 16px;margin:0 15px 12px">']
    for action, en, ru, hint_en, hint_ru in [
        ("save", "Save as default settings", "Сохранить как настройки по умолчанию",
         "Reuse switches, limits, supported choices and output variable names for new actions. No request data or credentials are stored.",
         "Для новых действий сохраняются флажки, лимиты, допустимые варианты и имена выходных переменных. Данные запроса и пароли не сохраняются."),
        ("reset", "Restore default settings", "Восстановить настройки по умолчанию",
         "Clear saved defaults and restore these controls to their initial values.",
         "Удалить сохранённые настройки и вернуть исходные значения этих полей."),
    ]:
        rows.append(f'<span {RADIO} title="<%= {label(hint_en, hint_ru)} %>">'
                    f'<input type="radio" id="CpDefaults_{action}" name="CpDefaults" value="{action}">'
                    f'<label for="CpDefaults_{action}"><%= {label(en, ru)} %></label>'
                    ' <i class="fa fa-question-circle help-input" style="margin-left:4px" aria-hidden="true"></i></span>')
    for status, en, ru in [
        ("save", "Defaults saved", "Настройки сохранены"),
        ("reset", "Defaults restored", "Настройки восстановлены"),
        ("error", "Local settings unavailable", "Локальные настройки недоступны"),
    ]:
        rows.append(f'<span role="status" data-cp-status="{status}" hidden><%= {label(en, ru)} %></span>')
    rows.append('</div>')
    rows.append(form_script("form_preferences.js", json.dumps(options, separators=(",", ":"))))
    return rows
