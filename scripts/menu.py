"""Offline information shown by the toolbox, independent of the worker thread."""
from html import escape
import json
import re
from pathlib import Path

TABS = {
    "version": ("Overview", "Обзор"),
    "profiles": ("Profiles", "Профили"),
    "examples": ("Examples", "Примеры"),
    "updates": ("Updates", "Обновления"),
}
REPO = "https://github.com/int3re/curlpro-bas"


def catalog(profiles):
    """Sort version components numerically, preserving platform and channel."""
    def key(name):
        m = re.fullmatch(r"([^-]+)-(\d+(?:\.\d+)*)-(.+)", name)
        if not m:
            return (name, "", (0,))
        family, version, platform = m.groups()
        parts = tuple(map(int, version.split(".")))
        return (family, platform, parts)

    ordered = sorted(profiles, key=lambda n: key(n)[2], reverse=True)
    ordered.sort(key=lambda n: key(n)[:2])
    latest = {}
    for name in ordered:
        family, platform, _ = key(name)
        if platform:
            latest.setdefault((family, platform), name)
    return ordered, list(latest.values())


def preset_checker():
    def source(name):
        return Path(__file__).with_name(name).read_text(encoding="utf-8").strip()

    return "(function () {\n" + source("fundata.js") + "\nreturn (\n" + source("browser_preset.js") + "\n);\n})()"


PRESET_CHECK = preset_checker()
PRESET_ERRORS = {
    "missing": ("Choose a file or paste a profile", "Выберите файл или вставьте профиль"),
    "large": ("Profile exceeds 1 MiB", "Размер профиля превышает 1 МиБ"),
    "format": ("Expected a curlPro profile with tls or based_on", "Нужен профиль curlPro с tls или based_on"),
    "fundataFormat": ("Check the flat Fundata export. Expected HTTP/2 and TLS 1.2–1.3.",
                      "Проверьте формат Fundata. Нужен плоский JSON для HTTP/2 и TLS 1.2–1.3."),
    "fundataPage": ("Copy the generated preset from section 05 of Fundata.",
                    "Готовый пресет не найден. Нажмите «Копировать» в разделе 05 Fundata."),
    "fundataBase": ("No compatible Chrome for Windows profile for this User-Agent.",
                    "Для этого User-Agent нет подходящего профиля Chrome для Windows."),
    "fundataTLS": ("Check the Fundata TLS version range, ciphers, groups, signatures and flags.",
                   "Проверьте диапазон TLS, шифры, группы, подписи и флаги Fundata."),
    "fundataHeaders": ("Check public headers, their order and client hints. Remove private header values.",
                       "Проверьте заголовки, их порядок и Client Hints. Удалите приватные заголовки."),
    "fundataH2": ("Check Fundata HTTP/2 settings, pseudo-header order, window and priority.",
                  "Проверьте параметры HTTP/2, порядок псевдозаголовков, окно и приоритет в Fundata."),
    "report": ("This is a connection report. Import the JSON file produced by curlPro capture. See Help.",
               "Это отчёт о соединении. Загрузите файл JSON из curlPro capture. Инструкция в разделе «Справка»."),
    "badname": ("Check the profile name. The name random is reserved.", "Проверьте имя профиля. Имя random зарезервировано."),
    "cycle": ("A profile cannot inherit itself", "Имя профиля должно отличаться от based_on"),
    "object": ("Enter a JSON object", "Нужен объект JSON"),
    "invalid": ("Check the JSON syntax", "Проверьте синтаксис JSON"),
    "unknown": ("Unknown built-in profile", "Нет такого встроенного профиля"),
}


def fundata_page(profiles):
    """Same checker as the two BAS forms, usable before upgrading a module."""
    template = Path(__file__).with_name("fundata.html").read_text(encoding="utf-8")
    chrome = [p for p in profiles if re.fullmatch(r"chrome-\d+-windows", p)]
    messages = {key: pair[1] for key, pair in PRESET_ERRORS.items()}
    return (template.replace("/*CHECKER*/", PRESET_CHECK)
            .replace("/*PROFILES*/", json.dumps(chrome))
            .replace("/*MESSAGES*/", json.dumps(messages, ensure_ascii=False).replace("<", r"\u003c")))


def toolbar(name, op, label, build, script):
    if op not in (*TABS, "settings", "configure"):
        return []
    version, core, profiles, devices = build
    def tr(en, ru):
        return "<%= " + label(en, ru) + " %>"

    def btn(text, attrs):
        return f'<button type="button" {attrs}>{text}</button>'

    def field(key, text):
        return f'<input type="search" data-cp-{key} placeholder="{text}" aria-label="{text}" autocomplete="off">'

    def copy(value):
        return btn(tr("Copy", "Копировать"), f'data-cp-copy="{escape(value)}"')

    styles = Path(__file__).with_name("menu.css").read_text(encoding="utf-8")
    rows = ["<style>" + styles + "</style>", '<div class="cp-menu">']
    if op in TABS:
        rows.append('<nav>')
        for key, title in TABS.items():
            pressed = str(key == op).lower()
            rows.append(btn(tr(*title), f'data-cp-tab="{key}" aria-pressed="{pressed}"'))
        rows.append("</nav>")

        def panel(key):
            hidden = "" if op == key else " hidden"
            rows.append(f'<div class="cp-panel" data-cp-panel="{key}"{hidden}>')

        panel("version")
        rows.append('<div class="cp-metrics">')
        for title, number, tab in [
            (tr("BAS module", "Модуль BAS"), version, "updates"),
            (tr("curlPro core", "Ядро curlPro"), core, "updates"),
            (tr("Built-in profiles", "Встроенные профили"), str(len(profiles)), "profiles"),
        ]:
            rows.append(btn(f'<span>{title}</span><strong>{escape(number)}</strong>', f'data-cp-go="{tab}"'))
        rows.append('</div><div class="cp-line"><span>' + tr("Build information", "Сведения о сборке") + '</span>' +
                    copy(f"CurlPro BAS {version} · curlPro {core} · {len(profiles)}") + '</div></div>')
        panel("examples")
        for title, text, sample in [
            (tr("GET request", "GET-запрос"), tr("Paste into the URL field and enable Save body.", "Вставьте в поле URL и отметьте «Тело ответа»."), "https://example.com/"),
            (tr("POST with JSON", "POST с JSON"), tr("Set Content-Type to application/json. Paste into the text editor.", "Выберите application/json и вставьте в поле «Текст»."), '{"message":"Hello","id":1}'),
            (tr("Request headers", "Заголовки запроса"), tr("Paste into the headers editor.", "Вставьте в редактор заголовков."), "Accept: application/json\nAccept-Language: ru"),
            (tr("Custom settings", "Пользовательские настройки"), tr("Paste into Settings → Use custom settings.", "Вставьте в «Настройки» → «Свои настройки JSON»."), '{"Timeout":45,"MaxRedirects":5,"UseKeepAlive":true}'),
        ]:
            rows.append(f'<details><summary>{title}</summary><p>{text}</p><div class="cp-line"><code>{escape(sample)}</code>{copy(sample)}</div></details>')
        rows.append(f'<div class="cp-line"><span>{REPO}</span>{copy(REPO)}</div></div>')
        panel("updates")
        rows.append(f'<div class="cp-line"><strong>CurlPro BAS {version}</strong>' +
                    btn(tr("Check GitHub", "Проверить на GitHub"), "data-cp-update") + '</div>')
        rows.append('<p data-cp-release role="status">' + tr("Query the latest public release. No files are changed.",
                    "Проверка покажет последнюю опубликованную версию. Файлы останутся без изменений.") + '</p>')
        url = REPO + "/releases/latest"
        rows.append(f'<div class="cp-line"><span>{url}</span>{copy(url)}</div></div>')
        panel("profiles")
    else:
        if op == "settings":
            rows.append('<div class="cp-line">' + field("option", tr("Find a setting, e.g. DNS, cache or HTTP/3", "Найти настройку, например DNS, кэш или HTTP/3")) +
                        btn(tr("Expand all", "Развернуть всё"), 'data-cp-expand aria-expanded="false"') + '</div>')
            rows.append('<small data-cp-empty hidden>' + tr("No matching settings", "Настройки не найдены") + '</small>')
        rows.append('<div class="cp-line cp-random-line">' +
                    btn('<i class="fa fa-random" aria-hidden="true"></i>' + tr("Random device", "Случайное устройство"),
                        'data-cp-random aria-pressed="false"') +
                    '<span>' + tr("One matching profile and device per session.", "Профиль и устройство выбираются один раз на сессию.") + '</span>' +
                    field("quick", tr("Paste Fundata or curlPro · Ctrl+V", "Вставьте Fundata или curlPro · Ctrl+V")) + '</div>')
        rows.append('<details data-cp-picker><summary>' + tr("Select a profile", "Выбрать профиль") + f' · {len(profiles)}</summary>')
    rows.append('<div class="cp-line">' + field("search", tr("Search by browser, version or OS", "Поиск по браузеру, версии или ОС")) +
                f'<span data-cp-count role="status">{len(profiles)}</span></div>')
    rows.append('<div class="cp-filters">')
    rows.append(btn(tr("Latest per series", "Последние версии"), 'data-cp-latest aria-pressed="false" title="' +
                    tr("Highest version in each installed browser and platform series", "Самая высокая версия в каждой серии браузера и ОС из установленного набора") + '"'))
    for text in ("", "Windows", "macOS", "Linux", "Android", "iOS", "iPadOS"):
        rows.append(btn(text or tr("All", "Все"), 'data-cp-platform="' + text.lower() + '" aria-pressed="' + str(not text).lower() + '"'))
    rows.append('</div><div class="cp-choices" data-cp-list></div>')
    rows.append('</div>' if op in TABS else '</details>')
    rows.append('<div role="status" data-cp-note hidden></div></div>')
    words = {
        "copied": ("Copied", "Скопировано"),
        "copy": ("Copy", "Копировать"),
        "choose": ("Select", "Выбрать"),
        "none": ("No profiles found", "Профили не найдены"),
        "loading": ("Checking…", "Проверяю…"),
        "newer": ("Update available", "Доступно обновление"),
        "latest": ("Latest release", "Последний релиз"),
        "error": ("Cannot reach GitHub. Run the Check for updates action in BAS.", "Не удалось связаться с GitHub. Выполните действие «Проверить обновления» в BAS."),
        "collapse": ("Collapse all", "Свернуть всё"),
        "expand": ("Expand all", "Развернуть всё"),
        "default": ("Profile default", "По умолчанию"),
        "random": ("Random device", "Случайное устройство"),
        "manual": ("Manual value", "Вручную"),
        "selected": ("Selected", "Выбран"),
        "runtime": ("Checked at runtime", "Проверка при выполнении"),
        **PRESET_ERRORS,
        "valid": ("Valid JSON object", "Синтаксис JSON верный"),
        "sample": ("Insert example", "Вставить пример"),
        "preset_help": ("curlPro settings JSON. Overrides matching client settings.", "JSON настроек curlPro. Заданные здесь поля имеют приоритет."),
        "oversize": ("Up to 64 KiB", "Допускается до 64 КиБ"),
        "readError": ("Select one UTF-8 JSON file", "Выберите один файл JSON в кодировке UTF-8"),
        "retained": ("Previous entry kept", "Сохранён прежний ввод"),
        "devices": ("Devices", "Устройства"),
        "dynamicSkipped": ("Dynamic hints per client", "Динамических подсказок на клиент"),
        "tlsImported": ("TLS from Fundata", "TLS из Fundata"),
    }
    ordered, latest = catalog(profiles)
    # Keep the canonical catalog in the same order as the DLL. Only the list
    # shown in the picker needs a different order.
    indices = {value: i for i, value in enumerate(profiles)}
    options = dict(name=name, version=version, profiles=profiles,
                   order=[indices[value] for value in ordered], latest=latest, picker=op not in TABS)
    if op == "settings":
        options["devices"] = devices
    options["words"] = {key: pair[0] for key, pair in words.items()}
    for pair in words.values():
        label(*pair)
    data = json.dumps(options, separators=(",", ":")).replace("<", r"\u003c").replace(">", r"\u003e")
    rows.append(script("form_menu.js", data + (",\n" + PRESET_CHECK if options["picker"] else "")))
    return rows
