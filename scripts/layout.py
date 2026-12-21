"""Build CurlPro forms with native BAS toolbox sections and visibility triggers."""

import json
from pathlib import Path

import options
from menu import toolbar

from builder_layout import builder_script
from crypto_layout import crypto_fields


REQUEST_OUTPUTS = {"Content": "GetContent", "Status": "GetStatus", "HeadersJson": "GetHeaders",
                   "FinalUrl": "SaveDetails", "Proto": "SaveDetails", "Error": "SaveDetails"}
INLINE = set("""
    Http3 Http1 UseProxy Follow UseCookies UseHeaders UseGlobalCallbacks
    ContentNotEmpty ContentAsJson CheckResponseCode NotContainsCode CheckResponseBody
    NotContainsBodyText CheckResponseHeaders NotContainsHeadersText Fail Rollback
    LogRetryErrors EnableDelay LogAddThreadSuccess LogAddThreadError
    UsePreset CustomPresetEnabled DebugModeInput DebugModeResult
""".split())
CHECKS = set(REQUEST_OUTPUTS.values()) | INLINE | options.CHECKS | set("""
    SaveOutputs LogOnly
    ParseJson ParseAsJson CheckMatch GetAllRedirectHeaders DelayPow AsyncMode WaitAsync
    ExecuteCallback DefaultHeaders UseChromeHints DebugMode DebugOnlyErrors DebugIgnoreConnectionErrors
    DebugToLog UseKeepAlive SetClientIndex WsSendFailOnError
""".split())
NUMBERS = {
    **options.NUMBERS,
    "ConnectTimeout": 3600, "ResponseTimeout": 3600, "Attempts": 10, "RetryDelay": 60000,
    "ContentLengthLimit": 64 * 1024 * 1024, "DebugCharLimit": 10000,
    "Index": 15, "HeaderId": 2147483647,
    "KeyLength": 4096, "Iterations": 2000000, "RandomSize": 4096,
    "DigestLength": 4096, "RandomMin": 9007199254740991, "RandomMax": 9007199254740991,
    "ScryptN": 131072, "ScryptR": 32, "ScryptP": 16, "ScryptMaxMemory": 256,
}
PAIRS = {"Method", "Url", "ConnectTimeout", "ResponseTimeout", "Attempts", "ActionName"}
VISIBLE = {
    "CacheMiB": "CacheEnabled", "CacheDir": "CacheEnabled",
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
    "WaitId": "WaitAsync",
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
    "settings": [(group, en, ru, " ".join(row[0] for row in entries))
                 for group, en, ru, entries in options.SESSION],
    "setheader": [("Single", "Single header", "Один заголовок", "Name Value")],
    "wsopen": [("Extra", "Connection options", "Параметры подключения", "Timeout ConnectTimeout MaxMessageSize WsHeaders Subprotocols WsProxy WsDirect WsOk Error")],
    "wssend": [("Extra", "Send options", "Параметры отправки", "Timeout WsOk Error")],
    "wsrecv": [("Extra", "On error", "При ошибке", "Error")],
    "restorecookies": [("Extra", "Restore mode", "Режим загрузки", "Mode")],
    "savecookies": [("Extra", "Snapshot name", "Имя снимка", "Snapshot")],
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


def arrange(name, op, fields, label, build):
    rows = [f'<div class="clearfix" id="CpForm{name}" data-cp-editor>']
    rows.extend(toolbar(name, op, label, build, form_script))
    if "Headers" in fields:
        rows.append("""<style>
        [data-cp-editor] textarea.cp-lined {
            border-radius:0; border-color:#ddd; box-shadow:none; background:#fff; color:#222;
        }
        [data-cp-editor] textarea.cp-lined:focus {border-color:#66afe9}
        [data-cp-editor] textarea.cp-lined::placeholder {color:#999;opacity:1}
        [data-cp-editor]#CpFormSetHeader textarea.cp-lined::placeholder {color:#333}
        </style>""")
    if op in ("request", "settings"):
        # Scope the compact section headers to this action. Preserve native keyboard controls.
        rows.append("""<style>
        [data-cp-editor] .toolbox-section-heading {
            box-shadow:none; border-radius:0!important; background:#f1f1f1!important;
            margin-top:3px!important; margin-bottom:3px!important;
        }
        [data-cp-editor] .toolbox-section-heading > label {
            font-size:12px; line-height:16px; font-weight:normal;
        }
        [data-cp-editor] .toolbox-section-heading:hover {background:#e9edf0!important}
        [data-cp-editor] .toolbox-section-heading small {font-size:11px;color:#36799a}
        [data-cp-editor].cp-waiting [data-cp-send-only] {display:none!important}
        [data-cp-editor].cp-inherit [data-cp-limit] {display:none!important}
        [data-cp-editor]:not(.cp-waiting) [data-cp-wait-only] {display:none!important}
        [data-cp-editor] [data-preserve-id="Status"] > .col-xs-12 {padding-left:25px}
        [data-cp-editor] [data-preserve-id="Profile"] > .col-xs-12 {padding-left:25px}
        [data-cp-editor] [data-preserve-id="SelectedProfile"] > .col-xs-12 {margin-top:10px}
        [data-cp-editor] .cp-body-type {visibility:hidden}
        [data-cp-editor] .input-group:hover .cp-body-type,
        [data-cp-editor] .input-group:focus-within .cp-body-type,
        [data-cp-editor] .cp-body-type.cp-expression {visibility:visible}
        @media(max-width:740px) {
            [data-cp-editor] .cp-pair > div {width:100%!important}
            [data-cp-editor] .cp-pair > div + div {margin-top:5px}
            [data-cp-editor] .toolbox-section-heading small {float:none!important;display:block}
        }
        </style>""")
    remaining = fields.copy()

    def place(keys):
        for key in keys.split():
            if key not in remaining:
                continue
            field = remaining.pop(key)
            # BAS checkbox_inline ignores visible_if_checked, unlike checkbox.
            if key in INLINE and VISIBLE.get(key) in fields:
                field = f'<span data-visible-if-checked="{VISIBLE[key]}">{field}</span>'
            if op == "request" and key in ("Follow", "TotalTimeout", "IdleTimeout", "RedirectLimit"):
                field = f'<span data-cp-limit>{field}</span>'
            if op == "request" and key in ("UseCookies", "UseHeaders", "Rollback", "BeforeRequestFunctionName",
                                          "Protocol", "GetAllRedirectHeaders"):
                field = f'<span data-cp-send-only>{field}</span>'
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
            title = label("Ctrl + V - Paste cURL, fetch or raw HTTP", "Ctrl + V - Вставить команду cURL, fetch или raw-сессию Fiddler")
            hint = label("Paste into an empty URL. Imports method, host, path and a supported media type. No credentials, query or body.",
                         "Вставьте в пустое поле Url. Переносятся метод, сервер, путь и поддерживаемый Content-Type. Пароли, параметры адреса и тело не переносятся.")
            renderer += (""".replace('</label>', '<small data-cp-send-only class="pull-right" title="' + _.escape("""
                         + hint + """) + '">' + _.escape(""" + title
                         + """) + ' <i class="fa fa-question-circle"></i></small></label>')""")
        rows.append("<%= " + renderer + " %>")

    def end():
        rows.append("<%= _.template($('#block_end').html())() %>")

    def pair(left, right, width=6):
        percent = {4: 31, 5: 38, 6: 50}[width]
        rows.append(f'<div class="row cp-pair" style="clear:both;margin:0 0 5px"><div class="col-xs-{width}" style="width:{percent}%">')
        place(left)
        rows.append(f'</div><div class="col-xs-{12-width}" style="width:{100-percent}%">')
        place(right)
        rows.append('</div></div>')

    def flags(keys):
        if any(k in remaining for k in keys.split()):
            rows.append(ROW)
            place(keys)
            rows.append('</div>')

    def rule(enabled, negative, value):
        # The original BAS checkbox continues to hold old projects' negation bit.
        rows.append(ROW)
        place(enabled)
        rows.append(f'<div data-visible-if-checked="{enabled}"><div style="display:flex;gap:15px">')
        rows.append('<span hidden>')
        place(negative)
        rows.append('</span>')
        for choice, en, ru in (("yes", "Contains", "Содержит"), ("no", "Does not contain", "Не содержит")):
            target = "Cp" + negative + choice
            checked = ' checked' if choice == "no" else ""
            rows.append(f'<span {RADIO}><input type="radio" name="Cp{negative}" id="{target}" value="{choice}"{checked}>'
                        f'<label for="{target}"><%= {label(en, ru)} %></label></span>')
        rows.append('</div></div></div>')
        place(value)

    def body():
        if "BodyMode" not in fields:
            place("Body ContentType")
            return
        # The BAS constructor is the sole saved value. The three radios are a view of it.
        rows.append('<div hidden>')
        place("BodyMode")
        rows.append('</div>')
        rows.append('<div style="display:flex;clear:both;flex-wrap:wrap;gap:4px 18px;margin:16px 15px">')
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

    if "SaveOutputs" in fields:
        output_keys = [key for key, widget in fields.items() if "#variable_constructor" in widget]
        output_widgets = [remaining.pop(key) for key in ["SaveOutputs", *output_keys]]
    if "LogOnly" in fields:
        result = next(key for key, widget in fields.items() if "#variable_constructor" in widget)
        remaining[result] = '<div data-cp-destination>' + remaining[result] + '</div>'
    if op == "request":
        begin("Request", "Request", "Запрос", True)
        wait_hint = label("Collect a background result. The request will not be sent again.",
                          "Получить результат фонового запроса. Повторной отправки не будет.")
        rows.append(f'<div data-cp-wait-only class="text-muted" style="margin:5px 15px"><%= {wait_hint} %></div>')
        rows.append('<div data-cp-send-only>')
        flags("Http3 Http1 UseProxy Follow")
        rows.append('</div>')
        flags("UseCookies UseHeaders UseGlobalCallbacks")
        rows.append('<div data-cp-send-only class="clearfix">')
        pair("Method", "Url", 4)
        paste_error = label("Check the URL, method and command format. Use a literal URL and JSON options for fetch.",
                            "Проверьте URL, метод и формат команды. Для fetch укажите URL строкой и параметры в JSON.")
        rows.append(f'<div class="text-danger col-xs-12" data-cp-paste-error role="status" hidden><%= {paste_error} %></div>')
        place("Headers")
        body()
        rows.append('<div data-cp-limit>')
        pair("ConnectTimeout", "ResponseTimeout")
        rows.append('</div>')
        place("FilePath")
        rows.append('</div>')
        end()
        begin("Save", "Response", "Ответ", True)
        place("GetStatus Status GetContent")
        rows.append('<div data-visible-if-checked="GetContent">')
        flags("ContentNotEmpty ContentAsJson")
        rows.append('</div>')
        place("Content Charset ContentLengthLimit GetHeaders GetAllRedirectHeaders HeadersJson")
        place("SaveDetails FinalUrl Proto Error")
        rows.append('<div data-cp-send-only class="clearfix">')
        place("CheckMatch")
        rows.append('<span data-visible-if-checked="CheckMatch">')
        rule("CheckResponseCode", "NotContainsCode", "InputValidCodes")
        rule("CheckResponseBody", "NotContainsBodyText", "Match")
        rule("CheckResponseHeaders", "NotContainsHeadersText", "InputValidHeaders")
        rows.append('</span></div>')
        end()
        begin("Errors", "Error", "Ошибка", True)
        flags("Fail Rollback")
        rows.append('<div data-cp-send-only class="clearfix">')
        pair("Attempts", "ActionName", 5)
        flags("LogRetryErrors EnableDelay")
        place("DelayPow RetryDelay")
        rows.append('</div>')
        end()
        begin("Handlers", "Request handlers", "Обработчики запроса")
        place("BeforeRequestFunctionName AfterRequestFunctionName RequestFunctionName FunctionName")
        end()
        begin("Async", "Asynchronous call", "Асинхронный вызов")
        place("AsyncMode")
        flags("LogAddThreadSuccess LogAddThreadError")
        place("WaitAsync WaitId")
        rows.append('<div data-cp-jobs>')
        place("ResultThreadId ThreadList")
        rows.append('</div>')
        end()
        begin("Script", "JavaScript", "JavaScript")
        place("ExecuteCallback Code")
        end()
        rows.append('<div data-cp-send-only class="clearfix">')
        begin("Transport", "Connection, cache and page settings", "Соединение, кэш и настройки страницы")
        place(" ".join(row[0] for row in options.REQUEST))
        end()
        rows.append('</div>')
        if remaining:
            rows.append('<details style="clear:both;margin:4px 15px"><summary style="cursor:pointer;font-size:12px">'
                        f'<%= {label("Additional CurlPro options", "Дополнительно для CurlPro")} %></summary>')
            place("Protocol Encoding")
            rows.append('<div style="clear:both"></div></details>')
    if op == "settings":
        flags("UsePreset CustomPresetEnabled")
        rows.append('<div class="clearfix" style="margin-left:10px" data-visible-if-checked="UsePreset">')
        place("DefaultHeaders UseChromeHints")
        rows.append('</div>')
        place("Profile CustomPreset")
    if op == "content":
        place("ParseJson Content Charset")
    if op == "wsrecv":
        place("Timeout WsOk Binary Frame")
    if op == "getheader":
        place("Name HeaderId Header")
    if op == "client":
        place("SetClientIndex Index Client")
    if op == "savecookies":
        place("ParseAsJson Saved")
    if op == "crypt":
        rows.extend(crypto_fields(remaining, label))

    groups = SECTIONS.get(op, [])
    grouped = {key for *_, keys in groups for key in keys.split()}
    place(" ".join(k for k in remaining if k not in grouped and k not in ("SelectedProfile", "Result")))
    for section, en, ru, keys in groups:
        if not any(k in remaining for k in keys.split()):
            continue
        if section == "Single":
            # The multiline editor is sufficient for a new block. Do not lose
            # legacy single-header values (including expressions) when editing.
            rows.append('<div data-cp-single>')
        if op == "settings":
            rows.append(f'<div class="clearfix" data-cp-group="{section} {en} {keys}">')
        begin(section, en, ru)
        if section == "Device":
            title = label("Devices for the selected profile", "Устройства выбранного профиля")
            rows.append(f'<div class="cp-devices" hidden><label for="CpDeviceList"><%= {title} %></label>'
                        '<select class="form-control" id="CpDeviceList"></select></div>')
            rows.append('<div data-cp-manual class="clearfix">')
            place("Device")
            rows.append('</div>')
        if section == "Debug":
            place("DebugMode")
            flags("DebugModeInput DebugModeResult")
        place(keys)
        end()
        if section == "Single" or op == "settings":
            rows.append('</div>')
    place("SelectedProfile Result")
    if "SaveOutputs" in fields:
        rows.extend(output_widgets)
    if remaining:
        raise ValueError(f"{name} has unplaced controls {remaining.keys()}")
    # BAS saves these alongside the action, independent of the user's local defaults.
    # Only the height is written here. The runtime command never reads these values.
    for key, widget in fields.items():
        if "use_textarea:true" not in widget:
            continue
        opts = ('id:"' + key + 'WindowHeight",description:"",default_selector:"string",'
                'disable_expression:true,disable_int:true,disable_type_chooser:true,value_string:""')
        rows.append("<div hidden><%= _.template($('#input_constructor').html())({" + opts + "}) %></div>")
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
    checks = sorted(CHECKS.intersection(fields) - {"InsecureSkipVerify", "LogOnly", "TrustEnv",
                                                   "DisableSameSite", "DisablePreflight"})
    numbers = {key: limit for key, limit in NUMBERS.items() if key in fields}
    if name == "WebsocketRecv":
        numbers["Timeout"] = 3600
    variables = [key for key, widget in fields.items() if "#variable_constructor" in widget]
    choices = {"BodyMode", "Protocol", "Encoding", "Charset", "InputEncoding", "OutputEncoding",
               "KeyEncoding", "ProxyType", "Method", "ContentType", "Mode", "IPVersion", "Profile",
               "Action", "Redirects", "HashAlgorithm", "SignatureEncoding", "KeyFormat",
               "UUIDNamespace", "SaltEncoding", "InfoEncoding"}
    allowed = sorted((choices | options.CHOICES).intersection(fields) - {"PostQuantum"})
    editors = [key for key, widget in fields.items() if "use_textarea:true" in widget]
    if not (checks or numbers or variables or allowed or editors):
        return []

    config = dict(name=name, checks=checks, numbers=numbers, variables=variables, choices=allowed, editors=editors)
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
    rows.append(form_script("form_preferences.js", json.dumps(config, separators=(",", ":"))))
    return rows
