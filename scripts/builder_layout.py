"""Localized labels for the two table views of the native POST inputs."""

import json


def builder_script(name, label, form_script):
    labels = {
        "field": ("Field name", "Имя поля"),
        "value": ("Value", "Значение"),
        "kind": ("Type", "Тип"),
        "text": ("Text", "Текст"),
        "file": ("File", "Файл"),
        "filename": ("File name without a path", "Имя файла без пути"),
        "mime": ("Part Content-Type", "Content-Type файла"),
        "custom": ("Other type", "Другой тип"),
        "data": ("Base64 or [[VARIABLE]]", "Base64 или [[ПЕРЕМЕННАЯ]]"),
        "insert": ("Add field", "Добавить поле"),
        "insertFile": ("Add file", "Добавить файл"),
        "remove": ("Remove row", "Удалить строку"),
        "source": ("Edit source", "Исходные данные"),
        "table": ("Show table", "Вернуться к таблице"),
        "literal": ("Use string mode to edit rows. Expressions stay in the BAS editor.",
                    "Таблица доступна в режиме string. Выражения редактируются в поле BAS."),
        "invalidPairs": ("Enter one name=value pair per line to use the table.",
                         "Для перехода к таблице укажите по одной паре имя=значение на строку."),
        "invalidJson": ("The table accepts text fields and Base64 file parts. Use the source editor for typed JSON or expressions.",
                        "Таблица поддерживает текстовые поля и файлы Base64. Для JSON с числами, объектами или выражениями используйте исходные данные."),
        "multipart": ("Choose multipart/form-data in Content-Type for file parts.",
                      "Для отправки файла выберите multipart/form-data в поле Content-Type."),
        "object": ("To add files or repeat names, use a JSON array of fields.",
                   "Для файлов и повторяющихся имён используйте JSON-массив полей."),
        "invalidName": ("Enter a field name without '=' or line breaks.",
                        "Укажите имя поля без знака «=» и переносов строки."),
        "duplicate": ("Object keys must be unique.", "Имена полей объекта должны быть уникальными."),
    }
    options = ["name:" + json.dumps(name)]
    options.extend(key + ":" + label(*titles) for key, titles in labels.items())
    return form_script("form_builder.js", "{" + ",".join(options) + "}")
