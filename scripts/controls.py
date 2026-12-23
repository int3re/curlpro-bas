"""Additional form controls. Keep the IDs used by saved actions stable."""

import options
from menu import TABS


def field(key, en, ru, value="", choices=()):
    return key, en, ru, value, choices


def check(key, en, ru, value=False):
    return field(key, en, ru, "true" if value else "false")


def extend(op, inputs, outputs):
    fields, results = list(inputs), list(outputs)
    if op in ("configure", "settings"):
        fields[:0] = [
            check("UseBrowserPreset", "Import browser profile", "Импорт профиля браузера"),
            field("BrowserPreset", "curlPro or Fundata JSON", "JSON curlPro или Fundata"),
        ]
    if op == "configure":
        fields.append(field("CACert", "Root CA file (PEM)", "Файл корневого сертификата (PEM)"))
    fields.extend(options.controls(op))
    if op in TABS or op == "settings":
        titles = {
            "version": ("Save versions and count to variables", "Записать версии и число профилей в переменные"),
            "profiles": ("Save all profiles to a variable", "Записать полный список профилей в переменную"),
            "examples": ("Save example and link to variables", "Записать пример и ссылку в переменные"),
            "updates": ("Save update status to variables", "Записать результат проверки обновлений в переменные"),
            "settings": ("Save selected profile to a variable", "Записать выбранный профиль в переменную"),
        }
        fields.append(check("SaveOutputs", *titles[op]))
    if op in ("client", "url", "getstatus", "content", "getheaders", "getheader", "error", "waserror"):
        fields.append(check("LogOnly", "Show in BAS log instead of saving", "Показать в журнале BAS без записи в переменную"))
    if op == "settings":
        fields.extend([
            check("UsePreset", "Use a browser preset", "Встроенный профиль", True),
            check("CustomPresetEnabled", "Use custom settings", "Свои настройки JSON"),
            check("UseChromeHints", "Send requested Chrome Client Hints", "Chrome Client Hints по запросу", True),
            field("CustomPreset", "Custom settings (JSON)", "Пользовательские настройки (JSON)"),
            field("ClientCert", "Client certificate (PEM)", "Клиентский сертификат (PEM)"),
            field("ClientKey", "Path to a local key (PEM)", "Путь к локальному ключу (PEM)"),
            field("CACert", "Root CA file (PEM)", "Файл корневого сертификата (PEM)"),
            field("ProfileFilePath", "Create or load settings (.json)", "Создать или загрузить настройки клиента (.json)"),
            field("PreferredDNS", "Preferred DNS (IP list)", "Предпочитаемый DNS (IP через запятую)"),
            field("DNSOverHTTPS", "DNS over HTTPS", "DNS поверх HTTPS"),
            field("IPVersion", "IP version", "Версия IP", "auto", ["auto", "4", "6"]),
            check("DebugMode", "Enable diagnostics", "Включить отладку"),
            check("DebugModeInput", "Request metadata", "Параметры запроса", True),
            check("DebugModeResult", "Response metadata", "Параметры ответа", True),
            check("DebugOnlyErrors", "Errors only", "Только ошибки"),
            check("DebugIgnoreConnectionErrors", "Ignore connection errors", "Пропускать ошибки соединения"),
            field("DebugCharLimit", "Log entry limit", "Лимит символов на запись", "10000"),
            check("DebugToLog", "Write to BAS log", "Выводить в лог BAS", True),
            field("DebugFilePath", "Diagnostics file (.log, .jsonl)", "Файл отладки (.log, .jsonl)"),
            check("UseKeepAlive", "Keep connections alive", "Повторно использовать соединения"),
            field("GlobalBefore", "Global before-request function", "Функция BAS перед запросом"),
            field("GlobalAfter", "Global after-request function", "Функция BAS после запроса"),
            field("GlobalError", "Global error function", "Функция BAS при ошибке"),
        ])
        results.append(("SelectedProfile", "Selected preset", "Выбранный профиль", "_cpResult.profile"))
    if op == "request":
        fields.append(check("SaveDetails", "Save final URL, protocol and error", "URL, протокол и ошибка"))
        if any(f[0] == "Body" for f in inputs):
            fields.extend([
                field("BodyMode", "Body mode", "Режим данных", "raw"),
                field("FormFields", "One name=value per line", "Пары имя=значение, по одной в строке"),
                field("FormBuilder", "JSON object or array of fields", "JSON-объект или массив полей"),
            ])
        fields.extend([
            check("UseGlobalCallbacks", "Global handlers", "Глобальные обработчики", True),
            check("ContentNotEmpty", "Require non-empty body", "Тело не должно быть пустым"),
            check("ContentAsJson", "Parse JSON", "Парсить как JSON"),
            field("Charset", "Encoding", "Кодировка", "auto", ["auto", "utf-8", "windows-1251", "base64"]),
            field("ContentLengthLimit", "Body length limit (bytes, 0 inherits)", "Лимит тела в байтах (0 из настроек)", "0"),
            check("GetAllRedirectHeaders", "Include redirect headers", "Заголовки всех перенаправлений"),
            check("CheckResponseCode", "Check status", "Проверять статус"),
            check("NotContainsCode", "Exclude codes", "Исключить коды", True),
            field("InputValidCodes", "Status codes or ranges", "Коды ответа, например 200, 202–204"),
            check("CheckResponseBody", "Check body", "Проверять тело"),
            check("NotContainsBodyText", "Exclude body text", "Не содержит текст", True),
            check("CheckResponseHeaders", "Check headers", "Проверять заголовки"),
            check("NotContainsHeadersText", "Exclude header text", "Не содержит заголовок", True),
            field("InputValidHeaders", "Expected headers", "Заголовки для проверки"),
            field("ActionName", "Action name", "Название действия"),
            check("LogRetryErrors", "Log retry errors", "Лог ошибок при повторе"),
            check("EnableDelay", "Delay before retry", "Задержка перед повтором"),
            check("DelayPow", "Exponential backoff", "Удваивать задержку"),
            field("BeforeRequestFunctionName", "Before request", "Функция BAS перед запросом"),
            field("AfterRequestFunctionName", "After request", "Функция BAS после запроса"),
            field("RequestFunctionName", "On request error", "Функция BAS при ошибке"),
            check("AsyncMode", "Start in background", "Запустить в фоне"),
            check("LogAddThreadSuccess", "Log start", "Записать успешный запуск в лог"),
            check("LogAddThreadError", "Log start errors", "Записать ошибку запуска в лог", True),
            check("WaitAsync", "Collect an earlier result", "Дождаться фонового запроса"),
            field("WaitId", "Job ID (empty for oldest)", "ID запроса (пусто для первого)"),
            check("ExecuteCallback", "Run JavaScript for the response", "Выполнить JavaScript после запроса"),
            field("Code", "Local JavaScript (response)", "Локальный JavaScript, объект response"),
        ])
        results.extend([("ResultThreadId", "Background request ID", "ID фонового запроса", "_cpResult.job || 0"),
                        ("ThreadList", "Pending requests", "Список фоновых запросов", "_cpResult.jobs || []")])
    if op == "client":
        fields.append(check("SetClientIndex", "Set client index", "Установить индекс HTTP-клиента", True))
    if op == "savecookies":
        fields.append(check("ParseAsJson", "Return snapshot metadata as JSON", "Вернуть сведения о снимке как JSON", True))
        results[0] = (*results[0][:3], "(<%= inParseAsJson %> ? {snapshot:_cpResult.snapshot,count:_cpResult.count} : _cpResult.snapshot)")
    if op == "wssend":
        fields.append(check("WsSendFailOnError", "Fail on send error", "Вызывать fail() при ошибке отправки"))
    if op == "crypt":
        enc = ["auto", "utf8", "base64", "base64url", "hex"]
        fields.extend([
            field("InputEncoding", "Input encoding", "Кодировка данных", "auto", enc),
            field("OutputEncoding", "Output encoding", "Кодировка результата", "auto", enc),
            field("KeyEncoding", "Key encoding", "Кодировка ключа", "auto", enc + ["pem"]),
            field("Signature", "Signature", "Подпись"),
            field("KeyLength", "Derived bytes or RSA bits", "Длина ключа в байтах или биты RSA (0 по умолчанию)", "0"),
            field("Iterations", "Iterations", "Число итераций", "600000"),
            field("RandomSize", "Output size", "Размер результата", "32"),
            field("Alphabet", "Alphabet", "Алфавит"),
            field("RandomMin", "Minimum (inclusive)", "Минимум включительно", "0"),
            field("RandomMax", "Maximum (inclusive)", "Максимум включительно", "100"),
            field("UUIDNamespace", "Namespace or UUID", "Пространство имён или UUID", "dns", ["dns", "url", "oid", "x500"]),
            field("DigestLength", "Digest bytes (0 for default)", "Длина хеша в байтах (0 по умолчанию)", "0"),
            field("HashAlgorithm", "Hash algorithm", "Хеш-функция", "sha256", ["sha256", "sha384", "sha512"]),
            field("SignatureEncoding", "Signature encoding", "Кодировка подписи", "auto", ["auto", "base64", "base64url", "hex"]),
            field("KeyFormat", "Private key format", "Формат закрытого ключа", "pkcs8", ["pkcs8", "pkcs1"]),
            field("SaltEncoding", "Salt encoding", "Кодировка соли", "utf8", enc[1:]),
            field("InfoEncoding", "Context encoding", "Кодировка контекста", "utf8", enc[1:]),
            field("ScryptN", "Cost N", "Затраты N", "32768"),
            field("ScryptR", "Block size r", "Размер блока r", "8"),
            field("ScryptP", "Parallelization p", "Параллелизм p", "3"),
            field("ScryptMaxMemory", "Memory limit (MiB)", "Лимит памяти (МиБ)", "128"),
        ])
        results.extend([("PublicKey", "Public key (PEM)", "Открытый ключ (PEM)", "_cpResult.publickey"),
                        ("PrivateKey", "Private key (PEM)", "Закрытый ключ (PEM)", "_cpResult.privatekey")])
    return fields, results
