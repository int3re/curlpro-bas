"""Native controls shared between the session and individual network actions."""

PARTITION = [
    ("CookiePartitionMode", "Cookie partition context", "Контекст partitioned cookies", "", ["inherit", "auto", "same-site", "cross-site", "opaque"]),
    ("CookiePartitionSite", "Partition top-level site", "Сайт раздела cookies"),
    ("CookiePartitionOpaque", "Opaque context ID", "Идентификатор непрозрачного контекста"),
]
SESSION = [
    ("Transport", "HTTP and connections", "HTTP и соединения", [
        ("SessionProtocol", "Default protocol", "Протокол по умолчанию", "auto", ["auto", "http1", "h2", "h3"]),
        ("DisableAltSvc", "Disable automatic HTTP/3 upgrades", "Отключить автоматический переход на HTTP/3", False),
        ("UseKeepAlive",), ("MaxIdleConns", "Idle connections (0 = 64)", "Соединений в пуле (0 = 64)", 0, 65535),
        ("IdleConnTimeout", "Connection lifetime when idle (seconds, 0 = 300)", "Простой соединения в пуле (с, 0 = 300)", 0, 86400),
        ("DisableDecompression", "Keep compressed response bytes", "Оставлять ответ сжатым", False),
        ("Redirects",), ("MaxRedirects",), ("Limit",),
    ]),
    ("Timing", "Timeouts", "Тайм-ауты", [
        ("Timeout",), ("ConnectTimeout",),
        ("ResponseTimeout", "Response headers timeout (seconds)", "Ожидание заголовков ответа (с)", 0, 3600),
        ("IdleTimeout", "Response read idle timeout (seconds)", "Пауза при чтении тела (с)", 0, 3600),
        ("ExpectContinueTimeout", "Expect 100-continue (ms, 0 = 1000, -1 = send now)", "Expect 100-continue (мс, 0 = 1000, −1 = сразу)", 0, 60000),
    ]),
    ("Network", "Proxy, DNS and IP addresses", "Прокси, DNS и IP-адреса", [
        ("Proxy",), ("TrustEnv", "Use proxy environment variables", "Использовать прокси из переменных окружения", False),
        ("PreferredDNS",), ("DNSOverHTTPS",), ("IPVersion",),
        ("LocalAddress", "Local IP address", "Локальный IP-адрес"),
        ("Resolve", "Address overrides, host[:port]=IP[:port] per line", "Адреса, по одному host[:port]=IP[:port] на строку"),
        ("ResolveViaProxy", "Resolve through proxy", "Через прокси передавать имя или IP", "name", ["name", "ip"]),
    ]),
    ("Security", "TLS and certificates (mTLS)", "TLS и клиентские сертификаты (mTLS)", [
        ("ClientCert",), ("ClientKey",), ("CACert",),
        ("Resume", "Resume TLS sessions", "Возобновлять TLS-сессии", True),
        ("TicketCache", "TLS ticket group (empty for this client only)", "Группа TLS-билетов (пусто — только этот клиент)"),
        ("PostQuantum", "TLS key exchange", "Обмен ключами TLS", "profile", ["profile", "mlkem", "classic"]),
        ("InsecureSkipVerify", "Test only — disable server certificate verification", "Только для тестов — отключить проверку сертификата сервера", False),
    ]),
    ("Context", "Page, cookies and headers", "Страница, cookies и заголовки", [
        ("Cookies", "Keep session cookies", "Хранить cookies в сессии", True),
        ("RequestMode", "Request mode", "Режим запроса", "auto", ["auto", "navigate", "fetch"]),
        ("PageURL", "Initiating page URL", "URL страницы-источника"),
        ("TopLevel", "Top-level page URL", "URL верхней страницы"),
        *PARTITION,
        ("Credentials", "Fetch credentials", "Режим credentials для fetch", "same-origin", ["same-origin", "include", "omit"]),
        ("DisableSameSite", "Disable SameSite rules", "Отключить правила SameSite", False),
        ("DisablePreflight", "Disable CORS preflight", "Отключить предварительный запрос CORS", False),
        ("HeaderOrder", "Header order (comma separated, ... for profile order)", "Порядок заголовков через запятую, ... для порядка профиля"),
    ]),
    ("Device", "Browser device", "Устройство браузера", [
        ("Device", "Device name (empty for profile)", "Имя устройства (пусто — из профиля)", "", ["random"]),
        ("Devices", "Device list (JSON array)", "Список устройств (массив JSON)"),
    ]),
    ("Cache", "HTTP cache", "Кэш HTTP", [
        ("CacheEnabled", "Enable HTTP cache", "Включить кэш HTTP", False),
        ("CacheMiB", "Cache size in MiB (0 = automatic)", "Размер в МиБ (0 = автоматически)", 0, 65536),
        ("CacheDir", "Dedicated local directory (empty for memory)", "Отдельная локальная папка (пусто — в памяти)"),
    ]),
    ("Retry", "Automatic retries", "Автоматические повторы", [
        ("CoreRetries", "Extra retries (0 = disabled)", "Дополнительные попытки (0 = отключено)", 0, 9),
        ("RetryStatuses", "HTTP codes (comma separated)", "Коды HTTP через запятую"),
        ("RetryMethods", "Methods (default idempotent only)", "Методы (по умолчанию только идемпотентные)"),
        ("Backoff", "First retry delay (ms, 0 = 200)", "Первая задержка (мс, 0 = 200)", 0, 60000),
        ("MaxBackoff", "Maximum delay (ms, 0 = 10000)", "Максимальная задержка (мс, 0 = 10000)", 0, 60000),
        ("RespectRetryAfter", "Respect Retry-After", "Учитывать Retry-After", False),
    ]),
    ("Persistent", "Local settings file", "Локальный файл настроек", [("ProfileFilePath",)]),
    ("Debug", "Debugging", "Отладка", [(key,) for key in
        "DebugMode DebugModeInput DebugModeResult DebugOnlyErrors DebugIgnoreConnectionErrors DebugCharLimit DebugToLog DebugFilePath".split()]),
    ("Callbacks", "Global handlers", "Глобальные обработчики", [("GlobalBefore",), ("GlobalAfter",), ("GlobalError",)]),
]
REQUEST = [
    ("InheritLimits", "Use client timeouts and redirects", "Тайм-ауты и перенаправления из настроек клиента", False),
    ("TotalTimeout", "Total timeout (seconds, 0 inherits)", "Общий тайм-аут (с, 0 из настроек)", 0, 3600),
    ("IdleTimeout", "Response read idle timeout (seconds)", "Пауза при чтении тела (с)", 0, 3600),
    ("RedirectLimit", "Redirect limit (0 inherits)", "Лимит перенаправлений (0 из настроек)", 0, 100),
    ("NewConnection", "Open a new connection", "Открыть новое соединение", False),
    ("LocalAddress", "Local IP address", "Локальный IP-адрес"),
    ("CacheMode", "HTTP cache mode", "Использование кэша HTTP", "default",
     ["default", "no-store", "no-cache", "force-cache", "only-if-cached"]),
    ("Decompress", "Decompress response", "Распаковывать ответ", "inherit", ["inherit", "true", "false"]),
    ("ProfileHeaders", "Profile headers for this request", "Заголовки профиля для запроса", "inherit", ["inherit", "true", "false"]),
    ("HeaderOrder", "Header order (comma separated, ... for profile order)", "Порядок заголовков через запятую, ... для порядка профиля"),
    ("RequestMode", "Request mode", "Режим запроса", "", ["auto", "navigate", "fetch"]),
    ("PageURL", "Initiating page URL", "URL страницы-источника"),
    ("TopLevel", "Top-level page URL", "URL верхней страницы"),
    *PARTITION,
    ("Credentials", "Fetch credentials", "Режим credentials для fetch", "", ["same-origin", "include", "omit"]),
    ("Resource", "Resource type", "Тип ресурса", "", ["image", "script", "style", "font", "iframe", "video", "audio"]),
    ("CrossOrigin", "Resource crossorigin", "Режим crossorigin", "", ["anonymous", "use-credentials"]),
    ("Preflight", "CORS preflight", "Предварительный запрос CORS", "inherit", ["inherit", "true", "false"]),
]
SOCKET = [
    ("ConnectTimeout", "Connection timeout (seconds)", "Время ожидания соединения (секунды)", 0, 3600),
    ("MaxMessageSize", "Maximum message size (MiB)", "Максимальный размер сообщения (МиБ)", 16, 64),
    ("Subprotocols", "Subprotocols (comma separated)", "Подпротоколы через запятую"),
    ("WsHeaders", "Handshake headers", "Заголовки подключения"),
    ("WsProxy", "Proxy URL (empty inherits)", "URL прокси (пусто — из настроек)"),
    ("WsDirect", "Direct connection", "Прямое соединение", False),
]
FIELDS = {"settings": [row for *_, rows in SESSION for row in rows if len(row) > 1],
          "request": REQUEST, "wsopen": SOCKET}
ALL = [row for rows in FIELDS.values() for row in rows]
CHECKS = {row[0] for row in ALL if len(row) == 4}
NUMBERS = {row[0]: row[4] for row in ALL if len(row) == 5 and isinstance(row[4], int)}
CHOICES = {row[0] for row in ALL if len(row) == 5 and isinstance(row[4], list)} - {"Device"}


def controls(op):
    for row in FIELDS.get(op, []):
        key, en, ru = row[:3]
        value = row[3] if len(row) > 3 else ""
        choices = row[4] if len(row) == 5 and isinstance(row[4], list) else []
        yield key, en, ru, str(value).lower() if isinstance(value, bool) else str(value), choices
