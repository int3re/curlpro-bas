"""Short field-level explanations rendered by the native BAS help popup."""


MORE = {
    "proxy": [
        ("Leave the address empty for a direct connection.", "Пустая строка восстанавливает прямое соединение."),
        ("SOCKS5A resolves hostnames on the proxy.", "При выборе SOCKS5A имена разрешаются на прокси-сервере."),
        ("Select auto for a full URL.", "Если указан полный URL прокси, выберите тип auto."),
        ("Use a BAS variable for the password.", "Пароль лучше указать через переменную BAS."),
    ],
    "settings": [
        ("Type a browser, version or system to filter presets.", "Для поиска пресета введите название браузера, версию или систему."),
        ("Custom JSON options have priority.", "Параметры из пользовательского JSON имеют приоритет."),
        ("Persistent profiles exclude passwords and private keys.", "Постоянные профили не сохраняют пароли и закрытые ключи."),
    ],
    "setheader": [
        ("The editor applies to the current client.", "Заголовки используются в следующих запросах текущего клиента."),
        ("For example, Accept: suppresses the header.", "Например, Accept: удаляет заголовок."),
        ("Clear headers removes the saved list.", "Чтобы удалить список, используйте действие «Очистить заголовки»."),
        ("You may also supply a JSON object.", "Также можно указать заголовки в формате объекта JSON."),
    ],
    "examples": [
        ("First select a preset in Settings.", "Выберите профиль в действии «Настройки»."),
        ("For a GET request enter https://example.com/ and enable Save body.",
         "В действии «Get запрос» укажите https://example.com/ и включите «Тело ответа»."),
        ("The default variables are SAVED_STATUS and SAVED_CONTENT.", "Статус и тело сохранятся в SAVED_STATUS и SAVED_CONTENT."),
    ],
}


TIPS = {
    "Http3": ("Select HTTP/3 for this request. Leave both HTTP version boxes clear to use the protocol setting.",
              "Выбирает HTTP/3 для этого запроса. Снимите оба флажка версии HTTP, чтобы использовать настройку протокола."),
    "Http1": ("Select HTTP/1.1 for this request. HTTP/3 will be switched off.",
              "Выбирает HTTP/1.1 для этого запроса и отключает HTTP/3."),
    "UseProxy": ("Use the proxy configured on this HTTP client.", "Использовать прокси текущего HTTP-клиента."),
    "Follow": ("Follow redirects up to the client limit.", "Следовать перенаправлениям до лимита текущего клиента."),
    "UseCookies": ("Use cookies held by the current client.", "Использовать cookies, сохранённые в текущем клиенте."),
    "UseHeaders": ("Apply headers saved by Set header.", "Применить заголовки из действия «Установить заголовок»."),
    "UseGlobalCallbacks": ("Use the functions defined in Settings.", "Использовать функции, заданные в действии «Настройки»."),
    "Method": ("Select an HTTP method from the list.", "Выберите метод HTTP из списка."),
    "Url": ("Enter a complete HTTP or HTTPS URL.", "Укажите полный адрес с http:// или https://."),
    "Headers": ("Enter one header per line, for example Accept: application/json.",
                "Каждый заголовок с новой строки, например Accept: application/json."),
    "FormFields": ("Enter one name=value pair per line. Repeated names are allowed.",
                   "Введите по одной паре имя=значение на строку. Имена могут повторяться."),
    "FormBuilder": ("Use a JSON object or a list of name/value fields. Choose multipart/form-data for file parts.",
                    "Введите JSON-объект или список полей name/value. Для файлов выберите multipart/form-data."),
    "ContentType": ("Choose the media type used to encode the request data.", "Выберите тип содержимого для передачи данных."),
    "ConnectTimeout": ("Maximum time in seconds to establish a connection.", "Сколько секунд ждать установления соединения."),
    "ResponseTimeout": ("Maximum time in seconds for the request.", "Сколько секунд ждать выполнения запроса."),
    "FilePath": ("Specify a new local file. Existing files are never overwritten.",
                 "Укажите путь к новому локальному файлу. Существующий файл не перезаписывается."),
    "GetStatus": ("Save the numeric HTTP status. A connection error returns 0.",
                  "Сохранить числовой статус HTTP. При ошибке соединения возвращается 0."),
    "GetContent": ("Save the response body and choose the output encoding.", "Сохранить тело ответа в выбранной кодировке."),
    "GetHeaders": ("Save response headers as JSON.", "Сохранить заголовки ответа в JSON."),
    "CheckMatch": ("Check the response status, body or headers. Enable the checks you need.",
                   "Выберите проверки статуса, текста или заголовков ответа."),
    "InputValidCodes": ("Separate codes and inclusive ranges with commas, e.g. 200, 202-204.",
                        "Перечислите коды и диапазоны через запятую, например 200, 202-204."),
    "InputValidHeaders": ("Enter one header or text fragment per line.", "Введите по одному заголовку или фрагменту текста на строку."),
    "Fail": ("Call BAS fail() when the request fails.", "При ошибке запроса вызвать функцию BAS fail()."),
    "Rollback": ("Undo cookie changes made by a failed request.", "Отменить изменения cookies, внесённые неудачным запросом."),
    "Attempts": ("Includes the first request. A retry sends the request again.",
                 "Первая попытка входит в лимит. При повторе запрос будет отправлен заново."),
    "LogRetryErrors": ("Write failed attempts to the BAS log.", "Записывать неудачные попытки в журнал BAS."),
    "EnableDelay": ("Set a pause in milliseconds between attempts.", "Задать паузу в миллисекундах между попытками."),
    "AsyncMode": ("Start the request and save its ID for a later wait action.",
                  "Запустить запрос и сохранить его ID для получения результата в другом действии."),
    "WaitAsync": ("Get a background result by ID. Leave the ID blank to collect the oldest request.",
                  "Получить результат по ID. Оставьте ID пустым для самого раннего запроса."),
    "Profile": ("Filter by browser, version and OS separated by spaces.", "Для поиска введите браузер, версию и систему через пробел."),
    "UsePreset": ("Use the selected built-in profile.", "Применить выбранный встроенный профиль."),
    "CustomPresetEnabled": ("Show the JSON settings editor.", "Открыть редактор пользовательских параметров в JSON."),
    "DefaultHeaders": ("Apply the headers supplied by the selected profile.", "Применить заголовки выбранного профиля."),
    "Proxy": ("Leave empty for a direct connection.", "Оставьте поле пустым для прямого подключения."),
    "ProxyLogin": ("Leave empty if authentication is not needed.", "Если авторизация не требуется, оставьте поле пустым."),
    "UseChromeHints": ("Allow additional hints requested via Accept-CH.", "Разрешить отправку дополнительных подсказок по запросу Accept-CH."),
    "ActionName": ("Optional name for error messages.", "Необязательное название действия для текста ошибки."),
    "EnableDelay": ("Set a pause between attempts.", "Задать интервал между попытками."),
    "LogRetryErrors": ("Log errors between attempts.", "Выводить ошибки повторных попыток в лог BAS."),
    "ProxyType": ("Use auto for a proxy URL containing a scheme.", "Если в URL прокси указана схема, выберите auto."),
    "ProxyPassword": ("Use a BAS variable for the password.", "Для пароля используйте переменную BAS."),
    "ParseJson": ("Convert a JSON response into a BAS object.", "Преобразовать JSON в объект BAS."),
    "Charset": ("Select auto to let the client choose the encoding.", "Выберите auto для автоматического определения кодировки."),
}


def field_help(op, key, title, label):
    if key not in TIPS or key == "Url" and op != "request":
        return ""
    return ",help:{title:" + title + ",description:" + label(*TIPS[key]) + ",examples:[],plain_text:true}"
