"""Generate the three BAS editor templates for each native action."""

import json

DEFAULT = "chrome-158-windows"


def js(value):
    return json.dumps(value, ensure_ascii=False, separators=(",", ":"))


def generate(folder, profiles):
    folder.mkdir()
    actions, localize = [], {}

    def label(en, ru):
        localize[en] = {"ru": ru}
        return "tr(" + js(en) + ")"

    def action(name, en, ru, op, help_en, help_ru, inputs=(), outputs=(), method=None):
        base = "CurlPro_" + name
        ui = ['<div class="container-fluid">']
        select, args, preview = [], [], []
        payload = ['op:' + js(op)]
        if method:
            payload.append("method:" + js(method))

        for key, english, russian, default, choices in inputs:
            opts = "id:" + js(key) + ",description:" + label(english, russian)
            opts += ',default_selector:"string",disable_int:true,value_string:' + js(default)
            if choices:
                opts += ",variants:" + js([dict(value=v, description=v) for v in choices])
            ui.append("<%= _.template($('#input_constructor').html())({" + opts + "}) %>")
            var = "in" + key
            select.append(f'var {var} = GetInputConstructorValue("{key}",loader);')
            if key in ("Url", "Name", "Method", "Timeout", "Redirects"):
                select.append('if(!' + var + '.original.length){Invalid(' +
                              label("Required field", "Обязательное поле") + ' + " ' + key + '");return;}')
            args.append(var + ":" + var + '.updated || \'""\'')
            expr = "String(<%= " + var + " %>)"
            if key == "Timeout":
                expr = "Number(" + expr + ")"
            if key == "Redirects":
                expr = '(' + expr + '.toLowerCase() === "true")'
            payload.append(key.lower() + ":" + expr)
            if key in ("Profile", "Method", "Url", "Name"):
                preview.append("<prop name='" + key + "' />")

        async_call = op in ("request", "updates")
        data = "JSON.stringify({" + ",".join(payload) + "})"
        if async_call:
            code = ['native_async("curlprobas","call",' + data + ')!',
                    'var _cpResult = JSON.parse(_result());']
        else:
            code = ['var _cpResult = JSON.parse(native("curlprobas","sync_call",' + data + '));']
        if op != "request":
            code.append('if (!_cpResult.ok) { fail(_cpResult.error); }')

        for key, english, russian, expr in outputs:
            var = "out" + key
            opts = "id:" + js(key) + ",description:" + label(english, russian)
            opts += ',default_variable:"CURLPRO_' + key.upper() + '"'
            ui.append("<%= _.template($('#variable_constructor').html())({" + opts + "}) %>")
            select.append('var ' + var + ' = this.$el.find("#' + key + '").val().toUpperCase();')
            select.append('if(!/^[A-Z0-9_А-ЯЁ]+$/.test(' + var + ')){Invalid(' +
                          label("Invalid variable name", "Неверное имя переменной") + ');return;}')
            args.append(var + ':"VAR_" + ' + var)
            code.append("<%= " + var + " %> = " + expr + ";")
        if outputs:
            preview.append("<prop name='" + outputs[0][0] + "' is_variable='true' />")

        label(help_en, help_ru)
        ui.extend(['</div>', '<div class="tooltipinternal">',
                   '<div class="tr tooltip-paragraph-first-fold">' + help_en + '</div>', '</div>',
                   '''<%= _.template($('#back').html())({action:"executeandadd",visible:true}) %>'''])
        select.extend(["var code = loader.GetAdditionalData() + _.template($('#" + base +
                       "_code').html())({" + ",".join(args) + "});",
                       "code = Normalize(code,0);",
                       'BrowserAutomationStudio_Append("",BrowserAutomationStudio_SaveControls()+code,action,DisableIfAdd);'])
        for suffix, lines in (("interface", ui), ("select", select), ("code", code)):
            (folder / f"{base}_{suffix}.js").write_text("\n".join(lines) + "\n", encoding="utf-8")
        actions.append(dict(name=base, description=dict(en=en, ru=ru), is_element=False,
                            interface=f"internal/{base}_interface.js", select=f"internal/{base}_select.js",
                            code=[dict(name=base + "_code", file=f"internal/{base}_code.js")],
                            template=" → ".join(preview) or en))

    action("Configure", "Configure session", "Настроить сессию", "configure",
           "Starts a fresh session in this thread. An empty proxy uses a direct connection.",
           "Создаёт новую сессию для текущего потока. Пустое поле прокси означает прямое соединение.",
           [("Profile", "curlPro profile", "Профиль curlPro", DEFAULT, profiles),
            ("Proxy", "Proxy URL (optional)", "URL прокси (необязательно)", "", []),
            ("Timeout", "Timeout in seconds (1–3600)", "Тайм-аут в секундах (1–3600)", "30", []),
            ("Redirects", "Follow redirects", "Следовать перенаправлениям", "true", ["true", "false"])])

    for name, en, ru, method in (("Get", "GET", "GET-запрос", "GET"),
                                  ("Post", "POST", "POST-запрос", "POST"),
                                  ("Request", "HTTP request", "HTTP-запрос", None)):
        fields = []
        if not method:
            fields.append(("Method", "HTTP method", "Метод HTTP", "GET",
                           ["GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"]))
        fields.append(("Url", "Request URL", "Адрес запроса", "", []))
        if method != "GET":
            fields.append(("Body", "Request body", "Тело запроса", "", []))
        fields.extend([("Headers", "Request headers (JSON object)", "Заголовки запроса (JSON-объект)", "{}", []),
                       ("Protocol", "HTTP protocol", "Протокол HTTP", "auto", ["auto", "http1", "h2", "h3"]),
                       ("Encoding", "Body format (request and response)", "Формат тела запроса и ответа",
                        "utf8", ["utf8", "base64"])])
        action(name, en, ru, "request",
               "Returns status 0 and a message on transport errors. HTTP errors keep their status and body.",
               "При ошибке соединения возвращает статус 0 и сообщение. Для HTTP-ошибок сохраняет код и тело ответа.",
               fields, [("Content", "Response body", "Тело ответа", '_cpResult.body || ""'),
                        ("Status", "HTTP status", "Код HTTP", "_cpResult.status || 0"),
                        ("HeadersJson", "Response headers (JSON)", "Заголовки ответа (JSON)",
                         "JSON.stringify(_cpResult.headers || {})"),
                        ("FinalUrl", "Final URL", "Конечный URL", '_cpResult.url || ""'),
                        ("Proto", "Response protocol", "Протокол ответа", '_cpResult.protocol || ""'),
                        ("Error", "Error message", "Текст ошибки", '_cpResult.error || ""')], method)

    action("SetHeader", "Set header", "Установить заголовок", "setheader",
           "Applies to subsequent requests in this thread.", "Применяется к следующим запросам потока.",
           [("Name", "Header name", "Имя заголовка", "", []),
            ("Value", "Header value", "Значение заголовка", "", [])])
    action("ClearHeaders", "Clear headers", "Очистить заголовки", "clearheaders",
           "Removes custom session headers.", "Удаляет добавленные заголовки сессии.")
    action("Reset", "Reset session", "Сбросить сессию", "reset",
           "Clears cookies, connections and settings for this thread.",
           "Закрывает соединения, очищает cookies и настройки текущего потока.")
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
    return actions, localize
