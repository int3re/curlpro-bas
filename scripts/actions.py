"""Generate the three BAS editor templates for each native action."""

import json

import handlers
import presentation
import workspace
from options import CHECKS as CORE_CHECKS
from menu import PRESET_CHECK, PRESET_ERRORS, TABS
from controls import extend
from form_hints import MORE, field_help
from layout import CHECKS, INLINE, NUMBERS, PAIRS, REQUEST_OUTPUTS, VISIBLE, arrange, preferences

DEFAULT = "chrome-158-windows"
WAIT_INPUTS = {"WaitId", "Encoding", "Charset", "ContentLengthLimit"}
WAIT_HANDLERS = {"Code", "AfterRequestFunctionName", "RequestFunctionName"}
# Only affects newly added blocks. Existing BAS projects restore values by the original field IDs.
SAVED = {
    "Status": "SAVED_STATUS", "Content": "SAVED_CONTENT", "HeadersJson": "SAVED_HEADERS",
    "Header": "SAVED_HEADER", "SelectedProfile": "IMPERSONATE", "Saved": "SAVED_COOKIES",
    "Client": "CURRENT_HTTPCLIENT_INDEX", "Failed": "HTTP_CLIENT_WAS_ERROR",
    "ResultThreadId": "THREAD_ID", "ThreadList": "THREAD_LIST",
}
ACTION_OUTPUTS = {
    "Url": {"FinalUrl": "SAVED_URL"},
    "GetHeaders": {"HeadersJson": "SAVED_ALL_HEADERS"},
    "Error": {"Error": "HTTP_CLIENT_ERROR_STRING"},
    "WebsocketRecv": {"WsOk": "WS_FRAME_READY", "Binary": "WS_FRAME_IS_BINARY", "Frame": "WS_FRAME_DATA"},
}


def js(value):
    return json.dumps(value, ensure_ascii=False, separators=(",", ":"))


def generate(folder, profiles, version, core, devices):
    folder.mkdir()
    actions, localize = [], {}

    def label(en, ru):
        if en in localize and localize[en]["ru"] != ru:
            raise ValueError(f"Conflicting BAS translations for {en!r}")
        localize[en] = {"ru": ru}
        return "tr(" + js(en) + ")"

    def action(name, en, ru, op, help_en, help_ru, inputs=(), outputs=()):
        inputs, outputs = extend(op, inputs, outputs)
        if op == "reset":
            inputs.extend(workspace.RESET)
        if op == "request":
            inputs.extend(workspace.REQUEST)
        if op == "settings":
            inputs.extend(workspace.BASE)
        input_keys = {i[0] for i in inputs}
        output_keys = {i[0] for i in outputs}
        def visible(key):
            if "SaveOutputs" in input_keys and key in output_keys:
                return ',visible_if_checked:"SaveOutputs"'
            return (",visible_if_checked:" + js(VISIBLE[key])
                    if VISIBLE.get(key) in input_keys else "")
        base = "CurlPro_" + name
        ui = ['<div class="container-fluid cp-action">']
        fields = {}
        select, args, preview = [], [], []
        payload = ['op:' + js(op)]
        if op in ("request", "wsopen", "updates", "batch", "pages", "download", "diagnose", "events", "graphql", "grpc", "listen"):
            payload.append('panel:typeof ScriptWorker!=="undefined" && typeof ScriptWorker.GetIsRecord==="function" && !!ScriptWorker.GetIsRecord()')
        if op == "request":
            select.append('var inWaitAsync = $("#WaitAsync").is(":checked");')
            select.append('var inInheritLimits = $("#InheritLimits").is(":checked");')

        for key, english, russian, default, choices in inputs:
            opts = "id:" + js(key) + ",description:" + label(english, russian)
            opts += ',default_selector:"string",disable_int:true,value_string:' + js(default)
            var = "in" + key
            if key in CHECKS:
                # BAS restores the saved checkbox after rendering. Old actions do
                # not have it, so they keep writing to their original variables.
                if key in ("SaveOutputs", "SaveDetails"):
                    default = '(typeof _GobalModel!=="undefined" && !!(_GobalModel.attributes && _GobalModel.attributes.isedit))'
                options = "id:" + js(key) + ",title:" + label(english, russian) + ",checked:" + default + visible(key)
                options += field_help(op, key, label(english, russian), label)
                inline = key in INLINE and (key != "DefaultHeaders" or op == "settings")
                widget = "checkbox_inline" if inline else "checkbox"
                fields[key] = "<%= _.template($('#" + widget + "').html())({" + options + "}) %>"
                if key not in ("WaitAsync", "InheritLimits"):
                    select.append('var ' + var + ' = $("#' + key + '").is(":checked");')
                args.append(var + ":" + var)
                if op == "content" and key == "ParseJson":
                    payload.append("contentasjson:<%= inParseJson %>")
                if key in workspace.FLAGS or key in CORE_CHECKS or key in ("AllCookies", "DefaultHeaders", "UseChromeHints", "UseProxy", "UseHeaders", "UseCookies", "Follow", "Rollback",
                           "ContentNotEmpty", "ContentAsJson", "GetAllRedirectHeaders", "DelayPow", "LogRetryErrors",
                           "NotContainsCode", "NotContainsBodyText", "NotContainsHeadersText", "AsyncMode", "WaitAsync",
                           "UseKeepAlive", "DebugMode", "DebugModeInput", "DebugModeResult", "DebugToLog",
                           "DebugOnlyErrors", "DebugIgnoreConnectionErrors"):
                    condition = (("<%= in" + VISIBLE[key] + " %> && ") if VISIBLE.get(key) in input_keys else "")
                    payload.append(key.lower() + ":" + condition + "<%= " + var + " %>")
                continue
            if key in NUMBERS or (key == "Timeout" and op == "wsrecv"):
                maximum = NUMBERS.get(key, 3600)
                minimum = {"HeaderId": -1, "ExpectContinueTimeout": -1, "Timeout": 1, "Attempts": 1}.get(key, 0)
                if key in ("RandomMin", "RandomMax"):
                    minimum = -maximum
                # Preserve the string selector on controls used by projects before 1.4.
                selector = ',value_string:' + js(default) if key in ("Index", "HeaderId", "Timeout") else ",disable_string:true"
                opts = ("id:" + js(key) + ",description:" + label(english, russian) +
                        ',default_selector:"int"' + selector + ',value_number:' + default +
                        ',min_number:' + str(minimum) + ',max_number:' + str(maximum))
            if op == "request" and key in PAIRS:
                opts += ",dont_use_top:true,dont_use_col:true"
            opts += visible(key)
            if key != "Headers":
                opts += field_help(op, key, label(english, russian), label)
            if key in handlers.CALLBACKS or key in ("BodyMode", "Code", "BrowserPreset"):
                opts += ",disable_expression:true"
            if choices:
                opts += ",variants:" + js(choices) + ",variants_are_text:true"
            if key in ("Code", "BrowserPreset"):
                opts += ",disable_type_chooser:true"
            if key == "BrowserPreset":
                opts += ",use_textarea:true,textarea_height:96,preserve_line_endings:true"
                fields[key] = "<%= _.template($('#input_constructor').html())({" + opts + "}) %>"
                # Imported JSON is data. Never pass it through the BAS variable
                # or expression processor, even when it contains nested arrays.
                errors = ",".join(key + ":" + label(*msg) for key, msg in PRESET_ERRORS.items())
                select.extend([
                    'var inBrowserPreset = inUseBrowserPreset ? this.$el.find("#BrowserPreset").val() : "";',
                    'if (inUseBrowserPreset) {',
                    'var checkBrowserPreset = ' + PRESET_CHECK + ';',
                    'var prepared = checkBrowserPreset(inBrowserPreset,' + js(profiles) + ');',
                    'var issue = prepared.error;',
                    'if (issue) { Invalid(({' + errors + '})[issue]); return; }',
                    'if (prepared.converted) inBrowserPreset = prepared.input;',
                    '}',
                ])
                args.append(r'inBrowserPreset:JSON.stringify(inBrowserPreset).replace(/[\u2028\u2029<>\[\]{}]/g,function(c){return "\\u"+("0000"+c.charCodeAt(0).toString(16)).slice(-4);})')
                payload.append('browserpreset:(<%= inUseBrowserPreset %> ? <%= inBrowserPreset %> : "")')
                continue
            if key in ("Body", "Headers", "Key", "Code", "FormFields", "FormBuilder", "CustomPreset", "InputValidHeaders", "Devices", "Resolve", "WsHeaders"):
                height = 88 if key == "Body" else 72
                if op == "setheader":
                    height = 180
                opts += ",use_textarea:true,textarea_height:" + str(height)
                if key == "Headers":
                    opts += ",disable_expression:true,disable_type_chooser:true,replace_linebreaks:true"
                elif key in ("Body", "Code", "FormFields", "FormBuilder", "CustomPreset", "Devices", "Resolve", "WsHeaders"):
                    opts += ",preserve_line_endings:true"
            if key in workspace.EDITORS:
                height = 88 if key in ("QueryText","Document","Items") else 62
                opts += f",use_textarea:true,textarea_height:{height},preserve_line_endings:true"
            fields[key] = "<%= _.template($('#input_constructor').html())({" + opts + "}) %>"
            # A wait action has no outgoing request. Do not resolve stale BAS
            # resources or expressions left in the original request controls.
            read = f'GetInputConstructorValue("{key}",loader)'
            if key == "Profile" and "UseBrowserPreset" in input_keys:
                read = 'inUseBrowserPreset ? {original:""} : ' + read
            if op == "request" and key not in WAIT_INPUTS and key not in WAIT_HANDLERS:
                read = 'inWaitAsync ? {original:""} : ' + read
                if key in ("ConnectTimeout", "ResponseTimeout", "TotalTimeout", "IdleTimeout", "RedirectLimit"):
                    read = 'inInheritLimits ? {original:""} : ' + read
            if key in ("CacheDir", "CacheMiB"):
                read = 'inCacheEnabled ? ' + read + ' : {original:""}'
            if key in ("Device", "Devices") and op=="settings":
                read = '$("#UsePreset").is(":checked") && inProfile.updated === \'"random"\' ? {original:""} : ' + read
            if op == "settings" and key == "CustomPreset":
                read = 'inCustomPresetEnabled ? ' + read + ' : {original:""}'
            if op == "frombrowser":
                enabled = "!inAllCookies" if key in ("Origin", "Name") else "inAllCookies"
                read = '(' + enabled + ') ? ' + read + ' : {original:""}'
            read = workspace.active_read(op, key, read)
            select.append(f'var {var} = {read};')
            if key in ("Method", "Timeout", "Redirects") and op != "tune" or (key == "Name" and op != "setheader") or (key == "Url" and op != "request"):
                required = "!inWaitAsync && " if op == "request" else ("!inAllCookies && " if op == "frombrowser" else "")
                select.append('if(' + required + '!' + var + '.original.length){Invalid(' +
                              label("Required field", "Обязательное поле") + ' + " ' + key + '");return;}')
            if key in handlers.CALLBACKS or key == "Code":
                if key in handlers.CALLBACKS:
                    select.append('if(' + var + '.original && !/^[a-zA-Z_А-Яа-яЁё][a-zA-Z_А-Яа-яЁё0-9]*$/.test(' +
                                  var + '.original)){Invalid(' + label("Expected a BAS function name",
                                  "Укажите имя функции BAS") + ');return;}')
                args.append(var + ":JSON.stringify(" + var + ".original)")
                continue
            args.append(var + ":" + var + '.updated || \'""\'')
            expr = "String(<%= " + var + " %>)"
            if (key in NUMBERS and key not in ("HeaderId", "Index")) or key in ("Timeout", "MaxRedirects", "Limit"):
                expr = "Number(" + expr + ")"
            if op == "wssend" and key == "Encoding":
                expr = '(' + expr + ' === "text" ? "utf8" : ' + expr + ')'
            if key == "Redirects":
                expr = '(' + expr + '.toLowerCase() === "true")'
            if key == "Protocol":
                expr = '(<%= inHttp3 %> ? "h3" : (<%= inHttp1 %> ? "http1" : ' + expr + '))'
            if key in ("Match", "InputValidCodes", "InputValidHeaders"):
                expr = '(<%= inCheckMatch %> && <%= in' + VISIBLE[key] + ' %> ? ' + expr + ' : "")'
                if key == "Match":
                    payload.append('match:""')
                    key = "InputValidBody"
            if key in ("RetryDelay", "ContentLengthLimit", "WaitId", "Index", "CustomPreset", "Profile") and VISIBLE.get(key) in input_keys:
                expr = '(<%= in' + VISIBLE[key] + ' %> ? ' + expr + ' : ' + ('0' if key in NUMBERS and key != "Index" else '""') + ')'
            if key == "Charset" and op == "request":
                expr = '(<%= inGetContent %> && (String(<%= inEncoding %>) !== "base64" || <%= inContentAsJson %>) ? ' + expr + ' : "")'
            if key in ("FormFields", "FormBuilder"):
                continue
            if key == "BodyMode":
                key = "PostMode"
            if key == "Body" and "BodyMode" in input_keys:
                expr = '(String(<%= inBodyMode %>) === "pairs" ? String(<%= inFormFields %>) : (String(<%= inBodyMode %>) === "advanced" ? String(<%= inFormBuilder %>) : ' + expr + '))'
            payload.append(key.lower() + ":" + expr)
            if key in ("ToolMode","Target","Scope","ConfigName","Profile", "Url", "Name", "Action", "Index", "Snapshot") or (key == "Method" and name == "Request"):
                preview.append("<prop name='" + key + "' hide_if_value_equals='' />")

        if op == "request":
            select.append('var _cpCheckResponse = !inWaitAsync && inCheckMatch;')
            for when, en_error, ru_error in [
                ('!inWaitAsync && !inUrl.original.length', "URL is required", "Укажите URL"),
                ('inWaitAsync && inAsyncMode', "Select start or wait", "Выберите запуск или ожидание"),
                ('inPreviewOnly && (inAsyncMode || inWaitAsync)', "Preview only works for synchronous requests", "Выключите фоновый режим для предпросмотра"),
                ('_cpCheckResponse && !inCheckResponseBody && !inCheckResponseCode && !inCheckResponseHeaders',
                 "Choose a response check", "Выберите проверку ответа"),
                ('_cpCheckResponse && inCheckResponseBody && !inMatch.original.trim()', "Enter the expected text", "Укажите ожидаемый текст ответа"),
                ('_cpCheckResponse && inCheckResponseCode && !inInputValidCodes.original.trim()', "Enter status codes", "Укажите коды ответа"),
                ('_cpCheckResponse && inCheckResponseHeaders && !inInputValidHeaders.original.trim()', "Enter expected headers", "Укажите заголовки"),
                ('inExecuteCallback && !inCode.original.trim()', "Enter callback code", "Введите код обработчика"),
            ]:
                select.append('if(' + when + '){Invalid(' + label(en_error, ru_error) + ');return;}')
            select.append("if(!inWaitAsync && inHttp3 && inHttp1){Invalid(" +
                          label("Select only one HTTP version", "Выберите одну версию HTTP") + ");return;}")
        async_call = op in ("request", "updates", "wsopen", "wssend", "wsrecv", "wsclose", "crypt",
                            "batch", "jobs", "pages", "events", "download", "diagnose", "graphql", "grpc", "listen", "monitor", "mock", "tune", "preset")
        if op == "frombrowser":
            payload.append("page:String(_result())")
        data = "JSON.stringify({" + ",".join(payload) + "})"
        if op == "request":
            wait_keys = {"op", "waitasync", "contentasjson", "contentnotempty"}
            wait_keys.update(k.lower() for k in WAIT_INPUTS)
            wait_data = [item for item in payload if item.partition(":")[0] in wait_keys]
            data = '(<%= inWaitAsync %> ? JSON.stringify({' + ",".join(wait_data) + '}) : ' + data + ')'
        if async_call:
            code = ['native_async("curlprobas","call",' + data + ')!',
                    'var _cpResult = JSON.parse(_result());']
        else:
            code = ['var _cpResult = JSON.parse(native("curlprobas","sync_call",' + data + '));']
        if op == "frombrowser":
            read_pref = """(function(n,origin){
                if(location.origin!==origin || !/^curlpro_pref_[a-zA-Z0-9_]{1,64}$/.test(n))return '{}';
                var items=document.cookie.split(/; */);
                for(var i=0;i<items.length;i++){
                    if(items[i].indexOf(n+'=')===0)
                        return JSON.stringify({origin:location.origin,name:n,found:true,value:items[i].slice(n.length+1)});
                }
                return '{}';
            })"""
            code.insert(0, '<% if (inAllCookies) { %>\n/*Browser*/\nsave_cookies(String(<%= inCookieDomain %>))!\n<% } else { %>\n' +
                        "page().script(" + js(read_pref) +
                        " + '(' + JSON.stringify(String(<%= inName %>)) + ',' + JSON.stringify(String(<%= inOrigin %>)) + ')')!\n<% } %>")
        if op not in ("request", "wsrecv", "wssend", "wsopen"):
            code.append('if (!_cpResult.ok) { fail(_cpResult.error); }')
        if op == "request":
            code = ['<% if (!inPreviewOnly) { %>', *handlers.before(), '<% } %>', *code,
                    '<% if (!inPreviewOnly) { %>', *handlers.after(), '<% } %>']
        if op == "settings":
            code.extend(handlers.configure())
        if op == "frombrowser":
            code.append('<% if(inAllCookies) { %>log("CurlPro · cookies " + _cpResult.count + " · expired " + _cpResult.expired + " · partitioned " + _cpResult.partitioned + " · opaque (isolated) " + _cpResult.opaque);<% } %>')
        if op in ("configure", "settings"):
            code.append('if (_cpResult.random) { log("CurlPro · " + _cpResult.profile + " · " + _cpResult.device); }')
        if op == "updates":
            code.append('log("CurlPro " + _cpResult.latest + "  " + _cpResult.link);')
        if op == "examples":
            code.append('log(_cpResult.text + "  " + _cpResult.link);')
        if op == "version":
            code.append('log("CurlPro BAS " + _cpResult.module + " · curlPro " + _cpResult.core + " · " + _cpResult.count);')
        if op == "profiles":
            code.append('log("CurlPro · " + (_cpResult.profiles || []).length);')
        if op == "reset":
            code.append('if(typeof _curlproCallbacks !== "undefined"){(_cpResult.cleared || []).forEach(function(i){delete _curlproCallbacks[i];});}')
        if op == "configure":
            code.append('if(typeof _curlproCallbacks !== "undefined"){delete _curlproCallbacks[_cpResult.index];}')
        if op == "tobrowser":
            write_pref = """(function(origin,pref){
                if(location.origin!==origin)return 'wrong origin';
                document.cookie=pref;
                return document.cookie.split(/; */).indexOf(pref.split(';')[0])>=0?'ok':'preference rejected';
            })"""
            code.extend(["page().script(" + js(write_pref) +
                         " + '(' + JSON.stringify(_cpResult.origin) + ',' + JSON.stringify(_cpResult.preference) + ')')!",
                         'if (String(_result()) !== "ok") { fail("Could not write browser preference"); }'])

        for key, english, russian, expr in outputs:
            var = "out" + key
            default_name = ACTION_OUTPUTS.get(name, {}).get(key, SAVED.get(key, "CURLPRO_" + key.upper()))
            if len(outputs) == 1:
                english, russian = "Result variable", "Переменная результата"
            opts = "id:" + js(key) + ",description:" + label(english, russian)
            opts += ",default_variable:" + js(default_name)
            opts += visible(key)
            help_text = field_help(op, key, label(english, russian), label)
            if not help_text:
                help_text = ",help:{title:" + label(english, russian) + ",description:" + label(
                    "Use a variable name without brackets.", "Укажите имя переменной без квадратных скобок.") + ",examples:[],plain_text:true}"
            opts += help_text
            fields[key] = "<%= _.template($('#variable_constructor').html())({" + opts + "}) %>"
            value = 'this.$el.find("#' + key + '").val().toUpperCase()'
            if "SaveOutputs" in input_keys:
                value = 'inSaveOutputs ? ' + value + ' : ' + js(default_name)
            if "LogOnly" in input_keys:
                value = 'inLogOnly ? ' + js(default_name) + ' : ' + value
            if VISIBLE.get(key) in input_keys or key in ("ResultThreadId", "ThreadList"):
                # Disabled outputs may contain an empty or unfinished variable name.
                enabled = "in" + VISIBLE[key] if key in VISIBLE else "(inAsyncMode || inWaitAsync)"
                value = enabled + ' ? ' + value + ' : ' + js(default_name)
            if op == "crypt":
                generate = '/^(rsa|ed25519)-generate$/.test(inAction.original)'
                hidden = generate if key == "Result" else "!" + generate
                # Dynamic operations may produce either kind of result.
                value = '(' + hidden + ' && /^[a-z0-9-]+$/.test(inAction.original) && !/^[A-Z0-9_А-ЯЁ]+$/.test(' + value + ') ? ' + js(default_name) + ' : ' + value + ')'
            select.append('var ' + var + ' = ' + value + ';')
            select.append('if(!/^[A-Z0-9_А-ЯЁ]+$/.test(' + var + ')){Invalid(' +
                          label("Invalid variable name", "Неверное имя переменной") + ');return;}')
            args.append(var + ':"VAR_" + ' + var)
            assignment = "<%= " + var + " %> = " + expr + ";"
            if "SaveOutputs" in input_keys:
                assignment = '<% if (inSaveOutputs) { %>' + assignment + '<% } %>'
            if "LogOnly" in input_keys:
                assignment = ('<% if (inLogOnly) { %>var _cpPreview = ' + expr +
                              '; log(typeof _cpPreview === "string" ? _cpPreview : JSON.stringify(_cpPreview));' +
                              '<% } else { %>' + assignment + '<% } %>')
            if op == "request" and key in REQUEST_OUTPUTS:
                control = "in" + REQUEST_OUTPUTS[key]
                if key == "Content":
                    control += " || inPreviewOnly"
                assignment = '<% if (' + control + ') { %>' + assignment + '<% } %>'
            if op == "request":
                if key in ("ResultThreadId", "ThreadList"):
                    assignment = 'if (_cpResult.job) { ' + assignment + ' }'
                elif key != "Error":
                    assignment = 'if (!_cpResult.pending) { ' + assignment + ' }'
            if key in ("PrivateKey", "PublicKey"):
                assignment = 'if (_cpResult.publickey) { ' + assignment + ' }'
            code.append(assignment)
        if op == "wssend":
            code.append('if (<%= inWsSendFailOnError %> && !_cpResult.ok) { fail(_cpResult.error); }')
        if op == "request":
            # FastExecuteScript compiles the continuation after _if into a new
            # function. A subsequent sync action can hoist its own _cpResult
            # there. Preserve the request's failure before crossing that boundary.
            code.append('var _cpRequestFailure = _cpResult.ok ? null : (_cpResult.error || "CurlPro request failed");')
            code.extend(['<% if (!inPreviewOnly) { %>', *handlers.finish(), '<% } %>'])
            code.append('if (<%= inFail %> && _cpRequestFailure !== null) { fail(_cpRequestFailure); }')
            preview.append("<prop name='Status' is_variable='true' show_if='GetStatus:checked' />")
        elif op in TABS:
            preview.append("<prop name='" + outputs[0][0] + "' is_variable='true' show_if='SaveOutputs:checked' />")
        elif outputs and op not in ("wsopen", "wssend", "client", "settings"):
            preview.append("<prop name='" + outputs[0][0] + "' is_variable='true' />")

        ui.extend(presentation.intro(op, fields, label, help_en, help_ru))
        ui.extend(arrange(name, op, fields, label, (version, core, profiles, devices)))
        if op not in TABS:
            ui.extend(presentation.footer(op, label, help_en, help_ru, MORE.get(op, []),
                                          preferences(name, fields, label)))
        ui.append('</div>')
        ui.append('''<%= _.template($('#back').html())({action:"executeandadd",visible:true}) %>''')
        select.extend(["var code = loader.GetAdditionalData() + _.template($('#" + base +
                       "_code').html())({" + ",".join(args) + "});",
                       "code = Normalize(code,0);",
                       'BrowserAutomationStudio_Append("",BrowserAutomationStudio_SaveControls()+code,action,DisableIfAdd);'])
        for suffix, lines in (("interface", ui), ("select", select), ("code", code)):
            (folder / f"{base}_{suffix}.js").write_text("\n".join(lines) + "\n", encoding="utf-8")
        actions.append(dict(name=base, description=dict(en=en, ru=ru), is_element=False,
                            interface=f"internal/{base}_interface.js", select=f"internal/{base}_select.js",
                            code=[dict(name=base + "_code", file=f"internal/{base}_code.js")],
                            template=" → ".join(preview)))

    for action_id, en, ru in (("Configure", "Select profile", "Выбрать профиль"),
                              ("Settings", "Settings", "Настройки")):
        action(action_id, en, ru, action_id.lower(),
           "Starts a fresh session in this thread. By default an empty proxy uses a direct connection.",
           "Создаёт новую сессию для текущего потока. По умолчанию пустое поле прокси означает прямое соединение.",
           [("Profile", "curlPro profile", "Профиль браузера", DEFAULT, ["random", *profiles]),
            ("Proxy", "Proxy URL (optional)", "URL прокси (необязательно)", "", []),
            ("Timeout", "Timeout in seconds (1–3600)", "Тайм-аут в секундах (1–3600)", "30", []),
            ("Redirects", "Follow redirects", "Переходить по редиректам", "true", ["true", "false"]),
            ("MaxRedirects", "Maximum redirects (1–100)", "Максимум перенаправлений (1–100)", "20", []),
            ("ConnectTimeout", "Connection timeout (0 inherits total)", "Тайм-аут соединения (0 для общего)", "0", []),
            ("Limit", "Response limit in MiB (1–64)", "Лимит ответа в МиБ (1–64)", "16", []),
            ("DefaultHeaders", "Profile headers", "Заголовки профиля", "true", ["true", "false"])])

    for name, en, ru, method in (("Get", "GET", "GET-запрос", "GET"),
                                  ("Post", "POST", "POST-запрос", "POST"),
                                  ("Request", "HTTP request", "HTTP-запрос", None)):
        methods = {"GET": ["GET", "HEAD", "OPTIONS", "DELETE"], "POST": ["POST", "PUT", "PATCH", "DELETE"]}
        fields = [("Method", "HTTP method", "Метод", method or "GET",
                   methods.get(method, ["GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"]))]
        fields.append(("Url", "URL", "URL", "", []))
        if method != "GET":
            fields.extend([("Body", "Request body", "Данные запроса", "", []),
                           ("ContentType", "Content-Type", "Content-Type", "application/x-www-form-urlencoded" if method else "",
                            ["application/x-www-form-urlencoded", "application/json", "multipart/form-data", "text/plain", "application/octet-stream"])])
        fields.extend([("Http3", "HTTP/3", "HTTP/3", "false", []),
                       ("Http1", "HTTP/1.1", "HTTP/1.1", "false", []),
                       ("UseProxy", "Use proxy", "Через прокси", "true", []),
                       ("Follow", "Follow redirects", "Переходить по редиректам", "true", []),
                       ("UseCookies", "Session cookies", "Cookies сессии", "true", []),
                       ("UseHeaders", "Session headers", "Заголовки сессии", "true", []),
                       ("Headers", "Headers (one per line)", "Заголовки, по одному в строке", "", []),
                       ("ConnectTimeout", "Connect (s)", "Соединение (с)", "5", []),
                       ("ResponseTimeout", "Response (s)", "Ответ (с)", "60", []),
                       ("FilePath", "Save to a new file", "Сохранить ответ в файл", "", []),
                       ("CheckMatch", "Check response", "Проверить ответ", "false", []),
                       ("Match", "Expected text", "Ожидаемый текст", "", []),
                       ("Fail", "Call fail() on error", "Вызывать fail() при ошибке", "true", []),
                       ("Rollback", "Restore cookies on failure", "Восстанавливать cookies при ошибке", "true", []),
                       ("Attempts", "Maximum attempts", "Максимум попыток", "1", []),
                       ("RetryDelay", "Retry delay (ms)", "Задержка перед повтором (мс)", "500", []),
                       ("Protocol", "HTTP protocol", "Протокол HTTP", "auto", ["auto", "http1", "h2", "h3"]),
                       ("Encoding", "Body format (request and response)", "Формат тела запроса и ответа",
                        "utf8", ["utf8", "base64"]),
                       ("GetContent", "Save body", "Тело ответа", "false", ["true", "false"]),
                       ("GetStatus", "Save status", "Статус ответа", "true", ["true", "false"]),
                       ("GetHeaders", "Save headers", "Заголовки ответа", "false", ["true", "false"])])
        action(name, en, ru, "request",
               "Returns status 0 and a message on transport errors. HTTP errors keep their status and body.",
               "При ошибке соединения возвращает статус 0 и сообщение. Для HTTP-ошибок сохраняет код и тело ответа.",
               fields, [("Content", "Response body", "Тело ответа", '(_cpResult.ok && (_cpResult.parsejson || (<%= inGetContent %> && <%= inContentAsJson %>)) ? JSON.parse(_cpResult.body) : (_cpResult.body || ""))'),
                        ("Status", "HTTP status", "Код HTTP", "_cpResult.status || 0"),
                        ("HeadersJson", "Response headers (JSON)", "Заголовки ответа (JSON)",
                         "JSON.stringify(_cpResult.allheaders || _cpResult.headers || {})"),
                        ("FinalUrl", "Final URL", "Конечный URL", '_cpResult.url || ""'),
                        ("Proto", "Response protocol", "Протокол ответа", '_cpResult.protocol || ""'),
                        ("Error", "Error message", "Текст ошибки", '_cpResult.error || ""')])

    action("SetHeader", "Set header", "Установить заголовок", "setheader",
           "Use one header per line. A colon without a value removes a header. A semicolon sends an empty value.",
           "По одному заголовку в строке. Двоеточие без значения удаляет заголовок. Точка с запятой отправляет пустое значение.",
           [("Name", "Header name", "Имя заголовка", "", []),
            ("Value", "Header value", "Значение заголовка", "", []),
            ("Headers", "Header list (JSON or lines)", "Список заголовков (JSON или строки)", "", [])])
    action("ClearHeaders", "Clear headers", "Очистить заголовки", "clearheaders",
           "Removes custom session headers.", "Удаляет добавленные заголовки сессии.")
    action("Reset", "Reset session", "Сброс", "reset",
           "Use custom for a selective reset. A full reset also removes snapshots.",
           "Выборочный сброс меняет только отмеченные группы. Полный удаляет и снимки. Для сброса транспорта завершите фоновые задания и WebSocket.")
    action("Profiles", "List profiles", "Список профилей", "profiles",
           "Returns the profiles built into this DLL.", "Возвращает список профилей, встроенных в DLL.",
           outputs=[("Profiles", "Profile list", "Список профилей", "_cpResult.profiles")])
    action("Version", "Versions", "Версии", "version",
           "Shows the installed module and core versions.", "Показывает версии модуля и ядра.",
           outputs=[("Version", "Module version", "Версия модуля", "_cpResult.module"),
                    ("Core", "curlPro version", "Версия curlPro", "_cpResult.core"),
                    ("Count", "Profile count", "Количество профилей", "_cpResult.count")])
    action("CheckUpdates", "Check for updates", "Проверить обновления", "updates",
           "Checks the latest GitHub release. No files are changed.",
           "Проверяет последний релиз на GitHub. Файлы остаются без изменений.",
           outputs=[("Available", "Update available", "Доступно обновление", "_cpResult.available"),
                    ("Latest", "Latest release", "Последний релиз", "_cpResult.latest"),
                    ("Link", "Release URL", "Ссылка на релиз", "_cpResult.link")])
    action("Proxy", "Proxy", "Прокси", "proxy",
           "Enter a proxy address or leave it empty for a direct connection.",
           "Укажите адрес прокси или оставьте поле пустым для прямого подключения.",
           [("Proxy", "Proxy URL or host and port", "Адрес и порт", "", []),
            ("ProxyType", "Proxy type", "Тип прокси", "SOCKS5A", ["SOCKS5A", "SOCKS5", "HTTP", "HTTPS", "auto"]),
            ("ProxyLogin", "Proxy login", "Логин прокси", "", []),
            ("ProxyPassword", "Proxy password (use a variable)", "Пароль прокси", "", [])])
    action("ClientId", "HTTP client index", "Индекс HTTP-клиента", "client",
           "Choose a client in this BAS thread. Clear the switch to read the current index.",
           "Выбирает клиент текущего потока. Снимите флажок, чтобы вернуть текущий индекс.",
           [("Index", "Client index", "Индекс HTTP-клиента", "0", [])],
           [("Client", "Active client", "Текущий клиент", "_cpResult.index")])
    for name, en, ru, field, expr in [
        ("Url", "Current URL", "Текущий URL", "FinalUrl", '_cpResult.url || ""'),
        ("GetHeaders", "Get headers", "Содержание заголовков", "HeadersJson", "JSON.stringify(_cpResult.headers || {})"),
        ("GetStatus", "Get status", "Статус ответа", "Status", "_cpResult.status || 0"),
        ("Error", "Last error", "Получить текст ошибки", "Error", '_cpResult.message || ""'),
        ("WasError", "Was there an error", "Была ли ошибка", "Failed", "_cpResult.failed")]:
        hint = {"Url": "Вернуть текущий URL HTTP-клиента.", "GetStatus": "Вернуть статус последнего ответа HTTP-клиента.",
                "GetHeaders": "Вернуть все заголовки последнего ответа в формате JSON.",
                "Error": "Вернуть текст последней ошибки HTTP-клиента.",
                "WasError": "Проверить, была ли ошибка у текущего HTTP-клиента."}
        action(name, en, ru, name.lower(), "Read the last result: " + en,
               hint[name], outputs=[(field, en, ru, expr)])
    action("Content", "Response content", "Содержание ответа", "content",
           "Read the last response as text or JSON.", "Вернуть тело ответа последнего запроса HTTP-клиента.",
           [("ParseJson", "Parse JSON", "Парсить как JSON", "false", []),
            ("Charset", "Encoding", "Кодировка", "auto", ["auto", "utf-8", "windows-1251", "base64"])],
           [("Content", "Response content", "Содержание ответа", '(<%= inParseJson %> ? JSON.parse(_cpResult.body) : (_cpResult.body || ""))')])
    action("GetHeader", "Get header", "Получить заголовок", "getheader",
           "Case-insensitive header lookup, counting from zero.", "Поиск без учёта регистра. Индексация с нуля.",
           [("Name", "Header name", "Имя заголовка", "Content-Type", []),
            ("HeaderId", "Header index (-1 for all)", "Номер (−1 для всех)", "-1", [])],
           [("Header", "Header value", "Значение заголовка", '_cpResult.value || ""')])
    action("SetError", "Set error", "Установить текст ошибки", "seterror",
           "An empty string clears the error.", "Пустая строка сбрасывает ошибку.",
           [("Text", "Message", "Сообщение", "", [])])
    slot = ("Snapshot", "Snapshot name", "Имя снимка", "default", [])
    action("SaveCookies", "Save cookies", "Сохранить cookies", "savecookies",
           "Save a named in-memory snapshot in this client until the BAS thread ends.",
           "Сохраняет снимок в памяти выбранного клиента до завершения потока.",
           [slot], [("Saved", "Saved snapshot", "Имя сохранённого снимка", "_cpResult.snapshot")])
    action("RestoreCookies", "Restore cookies", "Загрузить cookies", "restorecookies",
           "Replace or merge the current client's cookies with a named snapshot.",
           "Заменяет или дополняет cookies текущего клиента из сохранённого снимка.",
           [slot, ("Mode", "Restore mode", "Режим загрузки", "replace", ["replace", "merge"])])
    action("LoadCookiesFromBrowser", "Load cookies from browser", "Загрузить cookies из браузера", "frombrowser",
           "Copy the current BAS browser cookies into the selected HTTP client, including HttpOnly and session cookies.",
           "Переносит cookies браузера текущего потока BAS в выбранный HTTP-клиент, включая HttpOnly и сессионные cookies.",
           [("AllCookies", "All browser cookies", "Все cookies браузера", "true", []),
            ("CookieDomain", "Domain filter (empty for all)", "Фильтр доменов (пусто для всех)", "", []),
            ("CookieMode", "Import mode", "Режим переноса", "merge", ["merge", "replace"]),
            ("Origin", "Page origin (legacy)", "Источник страницы (старый режим)", "https://example.com", []),
            ("Name", "Preference cookie (legacy)", "Cookie настройки (старый режим)", "curlpro_pref_theme", [])])
    action("RestoreBrowserCookies", "Write browser preference", "Передать cookie настройки в браузер", "tobrowser",
           "Exchange one curlpro_pref_ preference with the current page. Use its HTTPS origin without a trailing slash.",
           "Передаёт одну настройку curlpro_pref_ текущей страницы. Укажите адрес HTTPS без пути и завершающего слеша.",
           [("Origin", "Page origin", "Источник страницы", "https://example.com", []),
            ("Name", "Preference cookie", "Имя cookie настройки", "curlpro_pref_theme", [])])
    timeout = ("Timeout", "Timeout in seconds (1–3600)", "Тайм-аут в секундах (1–3600)", "30", [])
    ws_result = [("WsOk", "Operation successful", "Успешное выполнение", "_cpResult.ok"),
                 ("Error", "Error message", "Текст ошибки", '_cpResult.error || ""')]
    action("WebsocketOpen", "Open WebSocket", "Открыть WebSocket", "wsopen",
           "Open a ws:// or wss:// connection for the selected client.",
           "Открывает соединение ws:// или wss:// для выбранного клиента.",
           [("Url", "WebSocket URL", "Адрес WebSocket", "", []), timeout], ws_result)
    action("WebsocketSend", "Send WebSocket frame", "WebSocket отправить фрейм", "wssend",
           "Send UTF-8 text or a Base64-encoded binary message.", "Отправляет текст UTF-8 или двоичные данные из Base64.",
           [("Body", "Frame data", "Данные фрейма", "", []),
            ("Encoding", "Frame type", "Тип фрейма", "text", ["text", "base64", "utf8"]), timeout], ws_result)
    action("WebsocketRecv", "Receive WebSocket frame", "WebSocket получить фрейм", "wsrecv",
           "Binary messages are returned as Base64. A timeout closes the connection.",
           "Двоичные сообщения возвращаются в Base64. Тайм-аут закрывает соединение.",
           [("Timeout", "Response timeout (seconds)", "Время ожидания ответа (секунды)", "5", [])],
           ws_result + [("Binary", "Binary frame", "Двоичный фрейм", "!!_cpResult.binary"),
                                   ("Frame", "Frame data", "Данные фрейма", '_cpResult.body || ""')])
    action("WebsocketClose", "Close WebSocket", "Закрыть WebSocket", "wsclose",
           "Close the current WebSocket.", "Закрывает WebSocket текущего клиента.")
    hashes = ["sha256", "sha224", "sha384", "sha512", "sha512-224", "sha512-256",
              "sha3-224", "sha3-256", "sha3-384", "sha3-512"]
    operations = hashes + ["hmac-" + h for h in hashes] + [
        "shake128", "shake256", "scrypt", "random-int", "uuid-v3", "uuid-v5",
        "chacha20-poly1305-encrypt", "chacha20-poly1305-decrypt",
        "xchacha20-poly1305-encrypt", "xchacha20-poly1305-decrypt", "rsa-pkcs1-sign", "rsa-pkcs1-verify",
        "aes-gcm-encrypt", "aes-gcm-decrypt", "rsa-oaep-encrypt", "rsa-oaep-decrypt",
        "rsa-generate", "rsa-pss-sign", "rsa-pss-verify", "ed25519-generate", "ed25519-sign", "ed25519-verify",
        "hkdf-sha256", "hkdf-sha512", "pbkdf2-sha256", "pbkdf2-sha512", "base64-encode", "base64-decode",
        "random-32", "random-bytes", "random-string", "uuid-v4", "convert"]
    action("Crypt", "Cryptographic operations", "Криптографические операции", "crypt",
           "UTF-8 input or Base64 ciphertext. Supply keys using local variables. See the README for formats.",
           "Ввод в UTF-8 или шифротекст Base64. Передавайте ключи через переменные. Форматы описаны в README.",
           [("Action", "Operation", "Операция", "aes-gcm-encrypt", operations),
            ("Body", "Input data", "Входные данные", "", []),
            ("Key", "Key", "Ключ", "", []),
            ("Salt", "Salt", "Соль", "", []),
            ("Info", "Context / AAD", "Контекст / AAD", "", [])],
           [("Result", "Output", "Результат", "_cpResult.value")])
    action("Examples", "Examples", "Примеры", "examples",
           "Return a quick example and documentation link.", "Возвращает пример и ссылку на документацию.",
           outputs=[("Example", "Usage example", "Пример использования", "_cpResult.text"),
                    ("Docs", "Documentation URL", "Ссылка на документацию", "_cpResult.link")])
    order = ("Proxy Reset Get Post Url Content GetHeaders GetStatus GetHeader SetHeader "
             "ClearHeaders SaveCookies RestoreCookies LoadCookiesFromBrowser RestoreBrowserCookies "
             "SetError Error WasError WebsocketSend WebsocketRecv ClientId Crypt Settings CheckUpdates Examples "
             "Request Configure Profiles Version WebsocketOpen WebsocketClose").split()
    for suffix,en,ru,tip,help_ru,inputs in workspace.actions(profiles):
        order.append(suffix)
        action(suffix,en,ru,suffix.lower(),tip,help_ru,inputs,
               [("Result","Result","Результат","_cpResult.value")])
    actions.sort(key=lambda item: order.index(item["name"].removeprefix("CurlPro_")))
    return actions, localize
