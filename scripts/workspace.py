"""Compact BAS actions. Field names are the saved project ABI."""
from controls import check, field

NUMERIC = dict(PerSecond=1000, PerMinute=60000, WaitSeconds=3600, PageCount=1000,
               FirstPage=1000000, MaxElapsed=3600000, EventCount=10000, MaxRows=5000,
               MemoryMiB=256, Reconnects=100)
FLAGS = {"PreviewOnly", "DropEmpty", "SortQuery", "RawQuery", "ResumeDownload",
         "AutoReconnect", "CaptureBodies"}
EDITORS = {"QueryPairs", "CommonQuery", "Schema", "Items", "Document", "Patch", "Variables", "QueryText", "Message64"}
MODE = lambda *values: field("ToolMode","Operation","Операция",values[0],values)
URL = field("Url","URL","URL")
TARGET = field("Target","Client index or alias","Индекс или имя клиента","current")
SCOPE = field("Scope","Apply to","Применить","client",["client","next","push"])
SELECT = field("Selection","Selected items","Выбранные параметры")
BASE = [field("BaseAddress","Base URL","Базовый URL"),field("CommonQuery","Shared name=value lines","Общие параметры, имя=значение"),
        field("PerSecond","Requests per second · 0 off","Запросов в секунду · 0 выкл.","0"),
        field("PerMinute","Requests per minute · 0 off","Запросов в минуту · 0 выкл.","0")]
QUERY = [field("QueryPairs","One name=value per line or JSON","Параметры, имя=значение или JSON"),
         check("DropEmpty","Skip empty values","Пропустить пустые"),
         check("SortQuery","Sort by key","Сортировать"),
         check("RawQuery","Already encoded","Уже закодировано")]
PATH = field("PathQuery","JSONPath · e.g. $.items[*]","JSONPath · например $.items[*]")
SCHEMA = field("Schema","JSON Schema","JSON Schema")
WAIT = field("WaitSeconds","Timeout (seconds)","Тайм-аут, с","30")
RESET = [MODE("legacy","custom","full","state","network","settings","cookies","headers","response","error","connections"),
         field("Target","Current, all, index or name","Клиент, индекс или имя","current",["current","all",*[str(i) for i in range(16)]]),SELECT]
REQUEST = QUERY + [check("PreviewOnly","Preview without sending","Предпросмотр без отправки"), PATH, SCHEMA,
                   field("Expected","Expected JSONPath value","Ожидаемое значение JSONPath"),
                   field("MaxElapsed","Max elapsed ms · 0 off","Время ответа до, мс · 0 выкл.","0")]
RESET_KEYS = {
    "cookies":"Cookies","headers":"Заголовки","response":"Последний ответ","error":"Ошибка","cache":"HTTP-кэш",
    "snapshots":"Снимки cookies","websocket":"WebSocket","jobs":"Фоновые запросы","connections":"Пул соединений",
    "proxy":"Прокси","profile":"Профиль","device":"Устройство","protocol":"Протокол","dns":"DNS","timeouts":"Тайм-ауты",
    "redirects":"Редиректы","limit":"Лимит ответа","retry":"Повторы","certificates":"Сертификаты",
    "debug":"Отладка","base":"URL и параметры","rate":"Скорость","stats":"Статистика","callbacks":"Обработчики",
    "scopes":"Временные настройки","mock":"Тестовый сервер"
}
TUNE_KEYS = dict(base="BaseAddress",query="CommonQuery",rate="PerSecond PerMinute",profile="Profile",
    device="Device",timeout="Timeout",protocol="SessionProtocol",proxy="Proxy",dns="PreferredDNS DNSOverHTTPS",
    retry="CoreRetries RetryStatuses RespectRetryAfter",limit="Limit",redirects="MaxRedirects",cache="CacheEnabled CacheMiB")
TUNE_LABELS = {k: RESET_KEYS.get(k,{"query":"Параметры URL","timeout":"Тайм-аут","base":"Базовый URL"}.get(k,k)) for k in TUNE_KEYS}
TUNE_LABELS["base"]="Базовый URL"

# Avoid resolving old expressions/resources in hidden fields. Dynamic selectors
# keep all their inputs, because BAS resolves those choices only at runtime.
ACTIVE_MODES = {
    "manage": {"Target":"inspect select rename", "Alias":"rename"},
    "preset": {"ConfigName":"save load delete", "Scope":"load"},
    "reset": {"Selection":"custom"},
    "tune": {"Scope":"patch", "Selection":"patch", "Patch":"patch"},
    "jobs": {"JobList":"all first success cancel", "WaitSeconds":"all first success"},
    "batch": {"WaitSeconds":"all first success"},
    "listen": {"Pattern":"wait", "WaitSeconds":"wait", "Reconnects":"start"},
    "monitor": {"MemoryMiB":"start", "MaxRows":"start"},
    "mock": {"Items":"http"},
}

def active_read(op, key, read):
    modes = ACTIVE_MODES.get(op, {}).get(key)
    if op == "listen" and key == "Reconnects":
        read = 'inAutoReconnect ? (' + read + ') : {original:""}'
    if op == "tune":
        group = next((name for name, keys in TUNE_KEYS.items() if key in keys.split()), None)
        if group:
            modes = "patch"
            read = ('(inSelection.updated === JSON.stringify(inSelection.original) && '
                    'inSelection.original.split(/[,\\s]+/).indexOf("' + group + '") < 0) '
                    '? {original:""} : (' + read + ')')
    if modes:
        return ('(inToolMode.updated === JSON.stringify(inToolMode.original) && '
                '"' + modes + '".split(" ").indexOf(inToolMode.original) < 0) '
                '? {original:""} : (' + read + ')')
    return read

def actions(profiles):
    return [
        ("Manage","HTTP clients","HTTP-клиенты","Inspect, select or rename a client in this BAS thread.",
         "Выберите клиент по номеру или имени. В списке видны настройки, открытые соединения и статистика.",
         [MODE("list","inspect","select","rename"),TARGET,field("Alias","New name","Новое имя")]),
        ("Preset","Configurations and environments","Конфигурации и окружения","Named settings live in this thread only.",
         "Сохраняет настройки в памяти потока без cookies и заголовков. Для окружений задайте отдельные имена.",
         [MODE("save","load","list","delete"),field("ConfigName","Configuration","Конфигурация","Development",["Development","Test","Production"]),SCOPE]),
        ("Tune","Change settings","Изменить настройки","Choose fields to change. Push saves the previous settings until pop.",
         "Отметьте только изменяемые поля. Для группы используйте «Сохранить и применить», в конце — «Вернуть». Перед сменой транспорта завершите задания и WebSocket.",
         [MODE("patch","pop","cancel"),SCOPE,SELECT,*BASE,field("Profile","Profile","Профиль","chrome-158-windows",["random",*profiles]),
          field("Device","Device","Устройство"),field("Timeout","Timeout (s)","Тайм-аут, с","30"),
          field("SessionProtocol","HTTP","Протокол","auto",["auto","http1","h2","h3"]),
          field("Proxy","Proxy address","Адрес прокси"),field("PreferredDNS","DNS","DNS"),field("DNSOverHTTPS","DoH","DNS over HTTPS"),
          field("CoreRetries","Retry count","Число повторов","2"),field("RetryStatuses","Retry statuses","Статусы повтора","429,503"),
          check("RespectRetryAfter","Respect Retry-After","Учитывать Retry-After",True),
          field("Limit","Response MiB","Лимит ответа, МиБ","16"),field("MaxRedirects","Redirect limit","Лимит редиректов","20"),
          check("CacheEnabled","HTTP cache","Кэш HTTP",True),field("CacheMiB","Cache MiB","Размер кэша, МиБ","16"),
          field("Patch","Additional preset values (JSON)","Дополнительные поля пресета (JSON)")]),
        ("Compose","URL builder","Конструктор URL","Build a URL without a request.","Соберите адрес без отправки. Для повторяющихся параметров используйте несколько строк с одним именем.",[URL,*QUERY]),
        ("Document","JSON tools","Работа с JSON","Leave input empty to use the last response.",
         "Пустой документ берётся из последнего ответа. JSONPath возвращает список. Внешние ссылки схемы отключены.",
         [MODE("select","pretty","compact","validate"),field("Document","JSON document","Документ JSON"),PATH,SCHEMA]),
        ("Batch","Parallel requests","Параллельные запросы","One URL per line or JSON array of requests. Up to eight jobs.",
         "До восьми URL по строкам или массив объектов с method, url, headers, body и contentType. Оставшиеся задания доступны по ID.",
         [MODE("all","first","success","start"),field("Items","URLs or request array","Адреса или JSON-запросы"),WAIT]),
        ("Jobs","Background jobs","Фоновые задания","List, collect or cancel background requests.",
         "Для ожидания всех заданий оставьте ID пустыми. Отмена требует явного списка.",
         [MODE("list","all","first","success","cancel"),field("JobList","Job IDs","Номера через запятую"),WAIT]),
        ("Pages","Pagination","Пагинация","Stop on empty results or an HTTP 204.",
         "Меняет номер страницы до пустого результата, HTTP 204 или заданного предела. JSONPath объединяет найденные элементы.",
         [URL,field("PageKey","Page parameter","Параметр страницы","page"),field("FirstPage","First page","Первая страница","1"),field("PageCount","Page limit","Лимит страниц","10"),PATH]),
        ("Download","Download file","Загрузить файл","Stream to a local file, resume with matching ETag and Content-Range.",
         "Пишет в .part, готовый файл не заменяет. Докачка требует исходный URL, сильный ETag и точный Content-Range. Прогресс виден в мониторе.",
         [URL,field("FilePath","Destination","Путь к новому файлу"),check("ResumeDownload","Resume partial file","Продолжить загрузку"),WAIT]),
        ("Diagnose","Connection test","Проверить соединение","HEAD on a fresh connection with transport timings.",
         "HEAD по новому соединению. Возвращает HTTP-статус, протокол и доступные замеры DNS, подключения и TLS.",[URL]),
        ("Events","Server-sent events","События SSE","Read up to the selected number of events.",
         "Читает поток text/event-stream до заданного числа событий, конца потока или тайм-аута.",[URL,field("EventCount","Events","Число событий","1"),WAIT]),
        ("Graphql","GraphQL","Запрос GraphQL","GraphQL over POST with JSON variables.",
         "Отправляет запрос GraphQL методом POST. Ответ содержит data и ошибки сервера, если они есть.",
         [URL,field("QueryText","Query","Запрос"),field("Variables","Variables (JSON)","Переменные JSON","{}"),field("OperationName","Operation name","Имя операции")]),
        ("Grpc","gRPC unary","Вызов gRPC","A direct unary RPC with a Base64 Protobuf payload.",
         "Унарный вызов по прямому HTTPS. Введите Protobuf в Base64. HTTP разрешён для локального стенда.",
         [URL,field("RPCMethod","RPC method","Метод RPC","/grpc.health.v1.Health/Check"),field("Message64","Protobuf · Base64","Protobuf · Base64"),WAIT]),
        ("Listen","WebSocket listener","Слушатель WebSocket","Start after opening a socket. Wait can filter messages with a regular expression.",
         "Сначала откройте WebSocket. Ожидание пропускает несовпавшие кадры. Статус показывает очередь, потери и переподключения.",
         [MODE("start","wait","status","stop"),field("Pattern","Message filter (regexp)","Фильтр сообщений (регулярное выражение)"),
          check("AutoReconnect","Reconnect","Переподключаться"),field("Reconnects","Reconnect limit","Попыток подключения","3"),WAIT]),
        ("Mock","Loopback mock","Тестовый сервер","Loopback HTTP routes or a gRPC health service.",
         "Поднимает локальный сервер на свободном порту до остановки или завершения потока. Возвращает URL.",
         [MODE("http","grpc","status","stop"),field("Items","HTTP routes (JSON)","Маршруты HTTP (JSON)",'[{"path":"/demo","status":200,"body":"ok"}]')]),
        ("Monitor","Traffic and statistics","Трафик и статистика","Live loopback dashboard for this BAS process. Treat its URL as private.",
         "Запуск возвращает приватную ссылку. Откройте её в браузере или кнопкой в сниффере. Содержимое тел собирается только по вашему выбору. Остановите монитор после проверки.",
         [MODE("stats","start","clear","stop"),field("MaxRows","Maximum entries","Максимум строк","500"),
          field("MemoryMiB","History size (MiB)","Память истории, МиБ","32"),
          check("CaptureBodies","Include bodies (may be sensitive)","Включить тела, могут содержать личные данные")]),
    ]
