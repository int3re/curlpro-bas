"""Build CurlPro forms with native BAS toolbox sections and visibility triggers."""

import json
from pathlib import Path

import options
import workspace
from menu import toolbar

from builder_layout import builder_script
from crypto_layout import crypto_fields


REQUEST_OUTPUTS = {"Content": "GetContent", "Status": "GetStatus", "HeadersJson": "GetHeaders",
                   "FinalUrl": "SaveDetails", "Proto": "SaveDetails", "Error": "SaveDetails"}
INLINE = set("""
    Http3 Http1 UseProxy Follow UseCookies UseHeaders UseGlobalCallbacks GetStatus GetHeaders GetContent SaveDetails
    ContentNotEmpty ContentAsJson CheckResponseCode NotContainsCode CheckResponseBody
    NotContainsBodyText CheckResponseHeaders NotContainsHeadersText Fail Rollback
    LogRetryErrors EnableDelay LogAddThreadSuccess LogAddThreadError
    UsePreset UseBrowserPreset CustomPresetEnabled DefaultHeaders UseChromeHints DebugModeInput DebugModeResult
    DropEmpty SortQuery RawQuery PreviewOnly
""".split())
CHECKS = set(REQUEST_OUTPUTS.values()) | INLINE | options.CHECKS | set("""
    SaveOutputs LogOnly AllCookies
    ParseJson ParseAsJson CheckMatch GetAllRedirectHeaders DelayPow AsyncMode WaitAsync
    ExecuteCallback DefaultHeaders UseChromeHints DebugMode DebugOnlyErrors DebugIgnoreConnectionErrors
    DebugToLog UseKeepAlive SetClientIndex WsSendFailOnError
""".split())
CHECKS.update(workspace.FLAGS)
NUMBERS = {
    **workspace.NUMERIC,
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
        ("Certificates", "TLS and certificates (mTLS)", "TLS и клиентские сертификаты (mTLS)", "CACert ClientCert ClientKey"),
        ("Resolver", "DNS and ECH", "DNS и ECH", "PreferredDNS DNSOverHTTPS"),
        ("Extra", "Advanced", "Дополнительно", "Redirects MaxRedirects Limit DefaultHeaders"),
    ],
    "settings": [(group, en, ru, " ".join(row[0] for row in entries))
                 for group, en, ru, entries in options.SESSION],
    "setheader": [("Single", "Single header", "Один заголовок", "Name Value")],
    "wsopen": [("Extra", "Connection options", "Параметры подключения", "Timeout ConnectTimeout MaxMessageSize WsHeaders Subprotocols WsProxy WsDirect WsOk Error")],
    "wssend": [("Extra", "Send options", "Параметры отправки", "Timeout WsOk Error")],
    "wsrecv": [("Extra", "On error", "При ошибке", "Error")],
}

BODY_MODES = [
    ("raw", "Body", "Raw body", "Текст"),
    ("pairs", "FormFields", "Name and value", "Имя и значение"),
    ("advanced", "FormBuilder", "Builder", "Конструктор"),
]
ROW = '<div class="cp-flags">'
RADIO = ('class="nice-form-group" style="--nf-input-size:14px;--nf-input-focus-border-color:#909090;'
         '--nf-input-border-color:#909090;display:flex;align-items:center;margin:5px 0;gap:1px"')


def form_script(filename, options):
    source = Path(__file__).with_name(filename).read_text(encoding="utf-8")
    return ("<% if (typeof document !== 'undefined' && typeof window !== 'undefined') {\n"
            + source + "(" + options + ");\n} %>")


def arrange(name, op, fields, label, build):
    rows = [f'<div class="clearfix" id="CpForm{name}" data-cp-editor>']
    rows.extend(toolbar(name, op, label, build, form_script))
    remaining = fields.copy()

    def place(keys):
        for key in keys.split():
            if key not in remaining:
                continue
            field = remaining.pop(key)
            if "ToolMode" in fields or key in ("QueryPairs", "PathQuery", "Schema", "Document", "Variables"):
                field = f'<div class="clearfix cp-field" data-cp-key="{key}">{field}</div>'
            # BAS checkbox_inline ignores visible_if_checked, unlike checkbox.
            if key in INLINE and VISIBLE.get(key) in fields:
                field = f'<span data-visible-if-checked="{VISIBLE[key]}">{field}</span>'
            if key == "UsePreset":
                field = f'<span data-cp-catalog>{field}</span>'
            if op == "request" and key in ("Follow", "TotalTimeout", "IdleTimeout", "RedirectLimit"):
                field = f'<span data-cp-limit>{field}</span>'
            if op == "request" and key in ("Http3", "Http1", "UseProxy", "Follow", "UseCookies", "UseHeaders", "Rollback", "BeforeRequestFunctionName",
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
            title = label("Ctrl + V in URL · cURL, fetch, HTTP", "Ctrl + V в URL · cURL, fetch, HTTP")
            hint = label("Paste into an empty URL. Imports method, host, path and a supported media type. No credentials, query or body.",
                         "Вставьте в пустое поле URL. Переносятся метод, сервер, путь и поддерживаемый Content-Type. Пароли, параметры адреса и тело не переносятся.")
            renderer += (""".replace('</label>', '<small data-cp-send-only class="pull-right" title="' + _.escape("""
                         + hint + """) + '">' + _.escape(""" + title
                         + """) + ' <i class="fa fa-question-circle"></i></small></label>')""")
        rows.append("<%= " + renderer + " %>")

    def end():
        rows.append("<%= _.template($('#block_end').html())() %>")

    def pair(left, right, width=6):
        percent = {4: 38, 5: 40, 6: 50}[width]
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
        rows.append(f'<div data-visible-if-checked="{enabled}"><div style="display:flex;flex-wrap:wrap">')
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
        rows.append('<div class="cp-body-switch">')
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
        remaining["LogOnly"] = '<div data-cp-log-native>' + remaining["LogOnly"] + '</div>'
    if op == "request":
        rows.append('<div class="clearfix" data-cp-pane="Main">')
        begin("Request", "Request", "Запрос", True)
        wait_hint = label("Collect a background result. The request will not be sent again.",
                          "Получить результат фонового запроса. Повторной отправки не будет.")
        rows.append(f'<div data-cp-wait-only class="text-muted" style="margin:5px 15px"><%= {wait_hint} %></div>')
        rows.append('<div data-cp-send-only class="clearfix">')
        pair("Method", "Url", 4)
        begin("Query", "URL parameters and preview", "Параметры URL и предпросмотр")
        place("QueryPairs")
        flags("DropEmpty SortQuery RawQuery PreviewOnly")
        end()
        rows.append('</div>')
        flags("Http3 Http1 UseProxy Follow UseCookies UseHeaders UseGlobalCallbacks")
        rows.append('<div data-cp-send-only class="clearfix">')
        paste_error = label("Check the URL, method and command format. Use a literal URL and JSON options for fetch.",
                            "Проверьте URL, метод и формат команды. Для fetch укажите URL строкой и параметры в JSON.")
        rows.append(f'<div class="text-danger col-xs-12" data-cp-paste-error role="status" hidden><%= {paste_error} %></div>')
        begin("RequestHeaders", "Request headers", "Заголовки запроса")
        place("Headers")
        end()
        body()
        rows.append('<div data-cp-limit>')
        pair("ConnectTimeout", "ResponseTimeout")
        rows.append('</div>')
        begin("SaveFile", "Save response to file", "Сохранить ответ в файл")
        place("FilePath")
        end()
        rows.append('</div>')
        end()
        begin("Save", "Response", "Ответ", True)
        flags("GetStatus GetContent GetHeaders SaveDetails")
        place("Status")
        rows.append('<div data-visible-if-checked="GetContent">')
        flags("ContentNotEmpty ContentAsJson")
        rows.append('</div>')
        place("Content Charset ContentLengthLimit GetAllRedirectHeaders HeadersJson")
        place("FinalUrl Proto Error")
        begin("Json", "JSONPath and validation", "JSONPath и проверка ответа")
        place("PathQuery Expected MaxElapsed Schema")
        end()
        rows.append('<div data-cp-send-only class="clearfix">')
        place("CheckMatch")
        rows.append('<span data-visible-if-checked="CheckMatch">')
        rule("CheckResponseCode", "NotContainsCode", "InputValidCodes")
        rule("CheckResponseBody", "NotContainsBodyText", "Match")
        rule("CheckResponseHeaders", "NotContainsHeadersText", "InputValidHeaders")
        rows.append('</span></div>')
        end()
        rows.append('</div><div class="clearfix" data-cp-pane="Errors">')
        begin("Errors", "On failure", "При ошибке", True)
        flags("Fail Rollback")
        rows.append('<div data-cp-send-only class="clearfix">')
        pair("Attempts", "ActionName")
        flags("LogRetryErrors EnableDelay")
        place("DelayPow RetryDelay")
        rows.append('</div>')
        end()
        rows.append('</div><div class="clearfix" data-cp-pane="Handlers">')
        begin("Handlers", "Request handlers", "Обработчики запроса")
        place("BeforeRequestFunctionName AfterRequestFunctionName RequestFunctionName FunctionName")
        end()
        begin("Script", "JavaScript", "JavaScript")
        place("ExecuteCallback Code")
        end()
        rows.append('</div><div class="clearfix" data-cp-pane="Async">')
        begin("Async", "Background requests", "Фоновые запросы")
        place("AsyncMode")
        flags("LogAddThreadSuccess LogAddThreadError")
        place("WaitAsync WaitId")
        rows.append('<div data-cp-jobs>')
        place("ResultThreadId ThreadList")
        rows.append('</div>')
        end()
        rows.append('</div><div class="clearfix" data-cp-pane="Transport">')
        rows.append('<div data-cp-send-only class="clearfix">')
        begin("Transport", "Connection, cache and page settings", "Соединение, кэш и настройки страницы")
        place(" ".join(row[0] for row in options.REQUEST))
        end()
        rows.append('</div>')
        place("Protocol Encoding")
        rows.append('</div>')
    if op in ("configure", "settings"):
        flags("UseBrowserPreset UsePreset CustomPresetEnabled")
        rows.append('<div class="cp-import clearfix" hidden>')
        rows.append('<div class="cp-import-bar"><button type="button" class="cp-chip" data-cp-file><%= ' +
                    label("Open JSON file", "Выбрать файл JSON") + ' %></button><span><%= ' +
                    label("Fundata · copy section 05 or drop saved HTML · up to 1 MiB",
                          "Fundata · скопируйте блок 05 или перетащите HTML · до 1 МиБ") +
                    ' %></span><button type="button" class="cp-chip" data-cp-sample><%= ' +
                    label("Profile example", "Пример профиля") +
                    ' %></button><button type="button" class="cp-chip" data-cp-clear><%= ' +
                    label("Clear profile", "Очистить профиль") + ' %></button></div>')
        place("BrowserPreset")
        rows.append('<output aria-live="polite"></output>')
        rows.append('<details data-cp-summary hidden><summary><%= ' +
                    label("How Fundata fields are applied", "Какие поля Fundata применились") +
                    ' %></summary><p data-cp-stats></p>')
        for en, ru in [
            ("http_headers and sec_fetch_mode_header_order set public headers and their order for navigation and Fetch.",
             "http_headers и sec_fetch_mode_header_order задают публичные заголовки и их порядок при переходе и Fetch."),
            ("http2_settings sets the initial HTTP/2 parameters. Window, priority, pseudo-header order and split_cookies come from the export.",
             "http2_settings задаёт начальные параметры HTTP/2. Окно, приоритет, порядок псевдозаголовков и разделение Cookie берутся из файла."),
            ("TLS settings are imported directly. Dynamic hints are drawn once per HTTP client. Hashes describe the source connection.",
             "Параметры TLS применяются из файла. Динамические подсказки выбираются один раз на HTTP-клиент. Хеши описывают исходное соединение."),
        ]:
            rows.append('<p><%= ' + label(en, ru) + ' %></p>')
        rows.append('</details><small><%= ' +
                    label("Saved in this block. Only use public profile settings. The core validates the profile at run time.",
                          "Профиль сохранится в блоке. Используйте только публичные настройки. При запуске ядро проверит профиль.") +
                    ' %></small></div>')
        rows.append('<div data-cp-catalog class="clearfix">')
        place("Profile")
        rows.append('</div>')
    if op == "settings":
        rows.append('<div class="clearfix" data-cp-profile-options style="margin-left:10px" data-visible-if-checked="UsePreset">')
        flags("DefaultHeaders UseChromeHints")
        rows.append('</div>')
        place("CustomPreset")
        rows.append('<div class="clearfix" data-cp-group="Defaults BaseAddress CommonQuery PerSecond PerMinute">')
        begin("Defaults", "Base URL and rate", "Базовый URL и скорость")
        place("BaseAddress CommonQuery")
        pair("PerSecond","PerMinute")
        end()
        rows.append("</div>")
    if "ToolMode" in fields:
        place("ToolMode")
    if op in ("tune","reset","preset"):
        place("Target ConfigName Scope")
    if "Selection" in fields:
        rows.append('<div data-cp-choice></div>')
        place("Selection")
    if op=="tune":
        for key in workspace.TUNE_KEYS.values():
            rows.append('<div class="clearfix" data-cp-option-keys="'+key+'">')
            if key == "PerSecond PerMinute":
                pair("PerSecond","PerMinute")
            else:
                place(key)
            rows.append('</div>')
    if op in ("pages", "events", "monitor"):
        if op == "pages":
            place("Url PageKey")
            pair("FirstPage","PageCount")
        if op == "events":
            place("Url")
            pair("EventCount","WaitSeconds")
        if op == "monitor":
            pair("MaxRows","MemoryMiB")
    if op=="compose":
        place("Url QueryPairs")
        flags("DropEmpty SortQuery RawQuery")
    if op == "content":
        place("ParseJson Content Charset")
    if op == "frombrowser":
        place("AllCookies")
        rows.append('<div data-visible-if-checked="AllCookies" class="clearfix">')
        place("CookieDomain CookieMode")
        rows.append('</div><div data-visible-if-unchecked="AllCookies" class="clearfix">')
        place("Origin Name")
        rows.append('</div>')
    if op == "wsrecv":
        place("Timeout WsOk Binary Frame")
    if op == "getheader":
        pair("Name","HeaderId")
        place("Header")
    if op == "client":
        place("SetClientIndex Index Client")
    if op == "savecookies":
        place("Snapshot ParseAsJson Saved")
    if op == "proxy":
        place("Proxy ProxyType")
        rows.append('<div class="cp-editor-caption"><%= ' + label("Optional authentication", "Авторизация, если нужна") + ' %></div>')
        rows.append('<div class="cp-auth">')
        place("ProxyLogin ProxyPassword")
        rows.append('</div>')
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
    if "ToolMode" in fields or op in ("compose","request","graphql","grpc","pages","events","download","diagnose"):
        rows.append(form_script("workspace.js",json.dumps(dict(name=name,op=op,
            labels=workspace.RESET_KEYS if op=="reset" else workspace.TUNE_LABELS if op=="tune" else {},
            groups=workspace.TUNE_KEYS if op=="tune" else {}),ensure_ascii=False)))
    if op == "crypt":
        rows.append(form_script("form_groups.js", json.dumps(name)))
    if "FormBuilder" in fields:
        rows.append(builder_script(name, label, form_script))
    if op == "request" or "LogOnly" in fields:
        rows.append(form_script("form_navigation.js", json.dumps(name)))
    rows.append(form_script("form_layout.js", json.dumps(name)))
    return rows


def preferences(name, fields, label):
    """Provide safe per-action defaults. Persist control values only from explicit lists."""
    checks = sorted(CHECKS.intersection(fields) - {"UseBrowserPreset", "InsecureSkipVerify", "LogOnly", "TrustEnv", "AllCookies",
                                                   "DisableSameSite", "DisablePreflight"})
    numbers = {key: limit for key, limit in NUMBERS.items() if key in fields}
    if name == "WebsocketRecv":
        numbers["Timeout"] = 3600
    variables = [key for key, widget in fields.items() if "#variable_constructor" in widget]
    choices = {"BodyMode", "Protocol", "Encoding", "Charset", "InputEncoding", "OutputEncoding",
               "KeyEncoding", "ProxyType", "Method", "ContentType", "Mode", "IPVersion", "Profile",
               "Action", "Redirects", "HashAlgorithm", "SignatureEncoding", "KeyFormat",
               "UUIDNamespace", "SaltEncoding", "InfoEncoding", "CookieMode"}
    allowed = sorted((choices | options.CHOICES).intersection(fields) - {"PostQuantum"})
    editors = [key for key, widget in fields.items() if "use_textarea:true" in widget]
    if not (checks or numbers or variables or allowed or editors):
        return []

    config = dict(name=name, checks=checks, numbers=numbers, variables=variables, choices=allowed, editors=editors)
    rows = [f'<div id="CpDefaults{name}" style="display:flex;flex-wrap:wrap;clear:both;margin:0 15px 12px">']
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
