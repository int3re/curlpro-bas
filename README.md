# CurlPro для BrowserAutomationStudio

[![CI](https://github.com/int3re/curlpro-bas/actions/workflows/module.yml/badge.svg)](https://github.com/int3re/curlpro-bas/actions/workflows/module.yml)
[Скачать модуль](https://github.com/int3re/curlpro-bas/releases/latest) · [Ядро curlPro](https://github.com/int3re/curlpro)

Нативный модуль BAS для Windows x64. Ядро [curlPro](https://github.com/int3re/curlpro) и его профили встроены в DLL. Для работы достаточно BAS. Установка Go, Python и Node.js требуется только разработчикам.

## Установка

1. Скачайте **CurlPro-BAS-…zip** из [последнего релиза](https://github.com/int3re/curlpro-bas/releases/latest). GitHub также предлагает исходный код в архиве Source code. Для импорта нужен именно архив с модулем.
2. Импортируйте ZIP через менеджер модулей BAS. Включите **CurlPro** в проекте и перезапустите BAS после замены DLL.
3. Добавьте действие **Версии**. Оно запишет версии модуля и ядра в `[[CURLPRO_VERSION]]` и `[[CURLPRO_CORE]]`, количество профилей в `[[CURLPRO_COUNT]]`. Это действие работает без сети.

Модуль имеет собственное имя и набор действий. Его можно устанавливать рядом с другими HTTP-модулями. Существующие действия сторонних модулей в проектах автоматически не заменяются.

## Первый запрос

Добавьте **GET-запрос**, укажите `https://example.com/` и оставьте остальные поля по умолчанию. Проверьте `[[CURLPRO_ERROR]]`, затем `[[CURLPRO_STATUS]]`. При успешном ответе HTML появится в `[[CURLPRO_CONTENT]]`.

Для отправки JSON выберите **POST-запрос** и укажите тело `{"message":"Привет"}` и заголовки `{"Content-Type":"application/json"}`. Адрес должен указывать на ваш HTTP-обработчик. Поля можно заполнить переменными BAS.

| Действие | Назначение |
| --- | --- |
| Настроить сессию | Новый профиль, прокси, тайм-аут в секундах и переходы по перенаправлениям |
| GET-запрос | Получение данных |
| POST-запрос | Отправка тела запроса |
| HTTP-запрос | GET, POST, PUT, PATCH, DELETE, HEAD или OPTIONS |
| Установить заголовок | Добавление заголовка к следующим запросам потока |
| Очистить заголовки | Сброс пользовательских заголовков сессии |
| Сбросить сессию | Закрытие соединений, удаление cookies и настроек текущего потока |
| Список профилей | Список встроенных имён в `[[CURLPRO_PROFILES]]` |
| Версии | Версии адаптера и ядра, число профилей |
| Проверить обновления | Сравнение с последним стабильным релизом на GitHub, результат в `[[CURLPRO_AVAILABLE]]`, `[[CURLPRO_LATEST]]` и `[[CURLPRO_LINK]]` |

В каждом потоке работает отдельная сессия. По умолчанию выбраны `chrome-158-windows`, прямое соединение, тайм-аут 30 секунд и переходы по перенаправлениям. Настройка сессии заново сбрасывает предыдущую. Поле прокси принимает URL с `http://`, `https://` или `socks5://`. Сертификаты TLS проверяются. Для HTTP/3 требуется доступность UDP на маршруте до сервера.

В полях запроса доступны `auto`, `http1`, `h2` и `h3`. В режиме `utf8` тело передаётся как текст, в режиме `base64` и ввод, и вывод используют Base64. Лимит тела ответа составляет 16 МиБ. Заголовки запроса задаются JSON-объектом со строковыми значениями.

| Переменная результата | Содержание |
| --- | --- |
| `CURLPRO_CONTENT` | Тело ответа |
| `CURLPRO_STATUS` | HTTP-код, включая 4xx и 5xx. При сбое запроса возвращается 0 |
| `CURLPRO_HEADERSJSON` | Строка JSON, содержащая имена заголовков и массивы значений |
| `CURLPRO_FINALURL` | Адрес после перенаправлений |
| `CURLPRO_PROTO` | Фактический протокол |
| `CURLPRO_ERROR` | Описание ошибки запроса или пустая строка |

## Обновления

GitHub Actions каждые шесть часов проверяет [стабильные релизы curlPro](https://github.com/int3re/curlpro/releases). Когда выходит более новая версия, сборка обновляет зависимость, берёт профили из того же релиза и увеличивает младшую версию BAS. Только после прохождения тестов workflow записывает изменения в `main` и публикует ZIP, SHA-256 и скрипт установки. Для внеочередной проверки запустите [Build and release BAS module](https://github.com/int3re/curlpro-bas/actions/workflows/module.yml) вручную.

Действие **Проверить обновления** обращается к GitHub только по явному вызову и не меняет файлы. Установить новую версию можно повторным импортом ZIP либо с помощью `Update-CurlProBAS.ps1` из релиза. Скрипт по умолчанию выбирает самую новую установленную версию BAS в `%APPDATA%\BrowserAutomationStudio\apps`.

```powershell
.\Update-CurlProBAS.ps1 -CheckOnly
```

Для установки закройте BAS и запустите команду из каталога со скачанным скриптом.

```powershell
.\Update-CurlProBAS.ps1
```

Для конкретной установки передайте `-BasPath` с путём к папке, где лежит `BrowserAutomationStudio.exe`. Скрипт сверяет ZIP с SHA-256 из GitHub Releases, проверяет манифест и сохраняет старую папку рядом с `custom`. Для отката закройте BAS и замените `custom\CurlPro` папкой резервной копии. Скрипт можно вызывать из собственного сценария запуска перед открытием BAS.

## Разработка

Нужны Windows x64, Go из `go.mod`, MinGW-w64 с GCC, Python 3.11+ и Node.js с npm. Для проверки редактора используется та же версия Underscore, что и в BAS 31.3.4. Она устанавливается только для тестов. При наличии локальной BAS можно задать `BAS_UNDERSCORE` с путём к `html\scenario\underscore-min.js`.

```powershell
python scripts/build.py
go vet -tags nofoxio ./...
go test -tags nofoxio ./...
python tests/test_dll.py
python tests/test_sync.py
npm ci --prefix tests --ignore-scripts --no-audit --no-fund
node tests/editor.cjs
.\tests\installer.ps1
```

Сборка создаёт `dist/CurlPro-BAS-<версия>.zip`. В `go.mod` объявлен путь Go-модуля `github.com/curlpro/curlpro`, а директива `replace` привязывает его к релизу `github.com/int3re/curlpro`. Команда `python scripts/sync_core.py vX.Y.Z` обновляет обе записи. Для самостоятельного релиза адаптера увеличьте `version.txt` в формате `major.minor`. Соответствующий тег GitHub имеет вид `vMAJOR.MINOR.0`.

CI проверяет экспортированные функции DLL через C ABI, локальный HTTP-сервер, все профили, генерацию кода действий и установку во временный каталог. Интерактивный запуск проекта в редакторе BAS требует отдельной проверки. Описание интерфейса приведено в [заголовке BAS](https://github.com/nguyendkn/BrowserAutomationStudio/blob/main/Solution/Modules/CurlWrapper/dll/moduledll.h).

Код распространяется под Apache-2.0. Сборка использует тег `nofoxio`. В ZIP находятся `LICENSE`, `NOTICE` ядра и лицензии зависимостей.
