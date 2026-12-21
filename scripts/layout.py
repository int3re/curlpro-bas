"""Group controls using BAS toolbox sections and native visibility triggers."""

REQUEST_OUTPUTS = {"Content": "GetContent", "Status": "GetStatus", "HeadersJson": "GetHeaders"}
INLINE = {"Http3", "Http1", "UseProxy", "UseCookies", "UseHeaders", "Follow", "Fail", "Rollback"}
CHECKS = set(REQUEST_OUTPUTS.values()) | INLINE | {"DefaultHeaders", "ParseJson", "CheckMatch"}
NUMBERS = {"ConnectTimeout": 3600, "ResponseTimeout": 3600, "Attempts": 10, "RetryDelay": 60000}
PAIRS = {"Method", "Url", "ConnectTimeout", "ResponseTimeout", "Attempts", "RetryDelay"}
SECTIONS = {

    "configure": [
        ("Session", "Connection settings", "Настройки соединения", "Proxy Timeout ConnectTimeout"),
        ("Extra", "Advanced", "Дополнительно", "Redirects MaxRedirects Limit DefaultHeaders"),
    ],
    "setheader": [("Single", "Single header", "Один заголовок", "Name Value")],
    "getheader": [("Index", "Value index", "Номер значения", "HeaderId")],
    "crypt": [
        ("Secret", "Key (AES, RSA, HMAC, HKDF)", "Ключ (AES, RSA, HMAC, HKDF)", "Key"),
        ("Kdf", "Salt and context", "Соль и контекст", "Salt Info"),
    ],
    "wsopen": [("Extra", "Connection options", "Параметры подключения", "Timeout WsOk Error")],
    "wssend": [("Extra", "Send options", "Параметры отправки", "Timeout WsOk Error")],
    "wsrecv": [("Extra", "Frame details", "Параметры фрейма", "WsOk Binary Error")],
    "client": [("Output", "Save current index", "Сохранить текущий индекс", "Client")],
    "restorecookies": [("Extra", "Restore mode", "Режим загрузки", "Mode")],
    "updates": [("Details", "Version and link", "Версия и ссылка", "Latest Link")],
}


def arrange(name, op, fields, label):
    rows = []
    remaining = fields.copy()

    def place(keys):
        for key in keys.split():
            if key in remaining:
                rows.append(remaining.pop(key))

    def begin(section, en, ru, opened=False):
        options = 'id:"Cp' + section + '",name:' + label(en, ru) + ',description:""'
        renderer = "_.template($('#block_start').html())({" + options + "})"
        if opened:
            # Match the expanded state of BAS ToggleToolboxSection, including its accessibility state.
            renderer += (".replace('display:none;width: 100vw','display:table-cell;width: 100vw')"
                         ".replace('fa-caret-right','fa-caret-down')"
                         ".replace('toolbox-section-heading','toolbox-section-heading is-open')"
                         """.replace('aria-expanded="false"','aria-expanded="true"')""")
        rows.append("<%= " + renderer + " %>")

    def end():
        rows.append("<%= _.template($('#block_end').html())() %>")

    def pair(left, right, width=6):
        rows.append(f'<div class="row"><div class="col-xs-{width}">')
        place(left)
        rows.append(f'</div><div class="col-xs-{12-width}">')
        place(right)
        rows.append('</div></div>')

    def flags(keys):
        rows.append('<div style="display:flex;flex-wrap:wrap;gap:4px 18px;margin:6px 15px">')
        place(keys)
        rows.append('</div>')

    if op == "request":
        begin("Request", "Request", "Запрос", True)
        flags("Http3 Http1 UseProxy Follow")
        flags("UseCookies UseHeaders")
        pair("Method", "Url", 4)
        place("Headers Body ContentType")
        pair("ConnectTimeout", "ResponseTimeout")
        place("FilePath")
        end()
        begin("Save", "Response", "Ответ", True)
        place("GetStatus Status GetContent Content GetHeaders HeadersJson CheckMatch Match")
        end()
        begin("Errors", "Error", "Ошибка", True)
        flags("Fail Rollback")
        pair("Attempts", "RetryDelay")
        place("Error")
        end()
        begin("Details", "Protocol, encoding and URL", "Протокол, кодировка и URL")
        place("Protocol Encoding FinalUrl Proto")
        end()
    if op == "settings":
        place("DefaultHeaders Profile")
        begin("Connection", "Connection settings", "Параметры соединения")
        place("Timeout ConnectTimeout Proxy")
        end()
        begin("Options", "Other options", "Другие опции")
        place("Redirects MaxRedirects Limit")
        end()
    if op == "content":
        place("ParseJson Content Charset")
    groups = SECTIONS.get(op, [])
    grouped = {key for *_, keys in groups for key in keys.split()}
    place(" ".join(k for k in remaining if k not in grouped))
    for section, en, ru, keys in groups:
        if not any(k in remaining for k in keys.split()):
            continue
        begin(section, en, ru)
        place(keys)
        end()
    if remaining:
        raise ValueError(f"{name} has unplaced controls {remaining.keys()}")
    return rows
