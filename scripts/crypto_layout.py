"""Native BAS controls for the five operation families of CurlPro_Crypt."""


GROUPS = (
    ("digest", "Digest", "Хеширование"),
    ("symmetric", "Symmetric", "Симметричные"),
    ("asymmetric", "Asymmetric", "Асимметричные"),
    ("kdf", "KDF", "KDF"),
    ("utilities", "Utilities", "Утилиты"),
)
MODES = (
    ("encrypt", "Encrypt", "Зашифровать"),
    ("decrypt", "Decrypt", "Расшифровать"),
    ("sign", "Sign", "Подписать"),
    ("verify", "Verify", "Проверить подпись"),
    ("generate", "Generate keys", "Создать ключи"),
)

# The heading and switch widgets are views of Action. BAS still persists exactly one
# operation and can restore old projects without newly introduced helper fields.
def crypto_fields(remaining, label):
    rows = ['<div role="group" style="display:flex;flex-wrap:wrap;gap:4px;margin:5px 15px 9px">']
    for group, en, ru in GROUPS:
        rows.append(f'<button type="button" class="btn btn-default btn-sm" aria-pressed="false" '
                    f'data-cp-operation="{group}"><%= {label(en, ru)} %></button>')
    rows.append('</div>')
    rows.append('<div style="display:flex;flex-wrap:wrap;clear:both;gap:5px 18px;margin:0 15px">')
    for mode, en, ru in MODES:
        rows.append(f'<span class="nice-form-group" style="--nf-input-size:14px;margin-top:5px" hidden><input type="radio" name="CpCryptoMode" '
                    f'id="CpCrypto{mode}" data-cp-mode="{mode}">'
                    f'<label for="CpCrypto{mode}"><%= {label(en, ru)} %></label></span>')
    rows.append('</div>')

    def line(*keys):
        present = [key for key in keys if key in remaining]
        if not present:
            return
        rows.append('<div style="display:flex;flex-wrap:wrap;clear:both">')
        for key in present:
            rows.append(f'<div class="clearfix" style="flex:1 1 320px;min-width:0" data-cp-field="{key}">')
            rows.append(remaining.pop(key))
            rows.append('</div>')
        rows.append('</div>')

    def note(context, en, ru):
        rows.append(f'<div class="text-muted" style="margin:0 15px 5px" data-cp-note="{context}" hidden>'
                    f'<%= {label(en, ru)} %></div>')

    line("Action")
    line("UUIDNamespace")
    note("uuid", "Enter the name in the data field.", "В поле данных укажите имя для UUID.")
    note("decrypt", "Enter the encrypted data.", "Укажите зашифрованные данные.")
    line("Body")
    line("InputEncoding", "DigestLength")
    title = label("Use HMAC", "Использовать HMAC")
    rows.append('<div style="margin:4px 15px 8px;--nf-input-size:14px" class="nice-form-group" hidden>'
                '<input type="checkbox" id="CpCryptoHmac" data-cp-hmac>'
                f'<label for="CpCryptoHmac"><%= {title} %></label></div>')
    note("private", "Use the private key.", "Используйте закрытый ключ.")
    note("public", "Use the public key.", "Используйте открытый ключ.")
    note("secret", "Enter the source secret in the key field.", "В поле ключа укажите исходный секрет.")
    line("Key")
    line("KeyEncoding", "HashAlgorithm")
    line("Signature")
    line("SignatureEncoding")
    line("Salt", "SaltEncoding")
    line("Info", "InfoEncoding")
    line("Iterations", "KeyLength", "KeyFormat")
    line("ScryptN", "ScryptR")
    line("ScryptP", "ScryptMaxMemory")
    line("RandomSize", "Alphabet")
    line("RandomMin", "RandomMax")
    # Keep new native fields accessible until they receive operation-specific rules.
    for key in list(remaining):
        if key not in {"OutputEncoding", "Result", "PublicKey", "PrivateKey"}:
            line(key)
    line("OutputEncoding")
    line("Result")
    line("PublicKey")
    line("PrivateKey")
    return rows
