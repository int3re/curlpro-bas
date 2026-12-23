"""Compare a Fundata export with hcapture samples from the real BAS project.

Usage: python tests/check_fundata_wire.py preset.json tls13.json tls12.json
This verifies protocol configuration and HTTP headers, without decrypting
third-party traffic. Captures must come from the local HTTPS test servers.
"""
import base64
from collections import Counter, defaultdict
import hashlib
import json
from pathlib import Path
import struct
import sys


def u16(data):
    assert len(data) % 2 == 0
    return list(struct.unpack('>' + 'H' * (len(data) // 2), data))


def grease(value):
    return value & 0x0F0F == 0x0A0A


def plain(values):
    return [v for v in values if not grease(v)]


def vector(data):
    assert int.from_bytes(data[:2], 'big') == len(data) - 2
    return data[2:]


def names(data):
    data = vector(data)
    out = []
    while data:
        n = data[0]
        assert n and len(data) >= n + 1
        out.append(data[1:n + 1].decode('ascii'))
        data = data[n + 1:]
    return out


def hello(encoded):
    record = base64.b64decode(encoded, validate=True)
    assert record[0] == 22 and len(record) == 5 + int.from_bytes(record[3:5], 'big')
    msg = record[5:]
    assert msg[0] == 1 and len(msg) == 4 + int.from_bytes(msg[1:4], 'big')
    body = msg[4:]
    offset = 35 + body[34]
    size = int.from_bytes(body[offset:offset + 2], 'big')
    ciphers = u16(body[offset + 2:offset + 2 + size])
    offset += size + 2
    offset += body[offset] + 1
    data = vector(body[offset:])
    exts = {}
    order = []
    while data:
        kind, size = struct.unpack('>HH', data[:4])
        assert len(data) >= size + 4 and kind not in exts
        exts[kind] = data[4:4 + size]
        order.append(kind)
        data = data[size + 4:]
    return ciphers, order, exts


CIPHERS = dict(zip([
    'TLS_AES_128_GCM_SHA256', 'TLS_AES_256_GCM_SHA384', 'TLS_CHACHA20_POLY1305_SHA256',
    'ECDHE-ECDSA-AES128-GCM-SHA256', 'ECDHE-RSA-AES128-GCM-SHA256',
    'ECDHE-ECDSA-AES256-GCM-SHA384', 'ECDHE-RSA-AES256-GCM-SHA384',
    'ECDHE-ECDSA-CHACHA20-POLY1305', 'ECDHE-RSA-CHACHA20-POLY1305',
    'ECDHE-RSA-AES128-SHA', 'ECDHE-RSA-AES256-SHA', 'AES128-GCM-SHA256',
    'AES256-GCM-SHA384', 'AES128-SHA', 'AES256-SHA'],
    [0x1301, 0x1302, 0x1303, 0xC02B, 0xC02F, 0xC02C, 0xC030, 0xCCA9, 0xCCA8,
     0xC013, 0xC014, 0x009C, 0x009D, 0x002F, 0x0035]))
GROUPS = {'X25519MLKEM768': 4588, 'X25519': 29, 'P-256': 23, 'P-384': 24}
SIGNATURES = dict(zip([
    'mldsa44', 'mldsa65', 'mldsa87', 'ecdsa_secp256r1_sha256', 'rsa_pss_rsae_sha256',
    'rsa_pkcs1_sha256', 'ecdsa_secp384r1_sha384', 'rsa_pss_rsae_sha384',
    'rsa_pkcs1_sha384', 'rsa_pss_rsae_sha512', 'rsa_pkcs1_sha512'],
    [0x904, 0x905, 0x906, 0x403, 0x804, 0x401, 0x503, 0x805, 0x501, 0x806, 0x601]))


def check(source, capture_paths):
    f = json.loads(source.read_text(encoding='utf-8-sig'))
    expected_ciphers = [CIPHERS[n] for n in f['ciphers'].split(',')]
    expected_groups = [GROUPS[n] for n in f['curves'].split(':')]
    expected_sigs = [SIGNATURES[n] for n in f['sig_hash_algs'].split(',')]
    expected_exts = set(map(int, f['tls_extension_order'].split('-')))
    expected_hints = dict(line.split(': ', 1) for line in f['client_hints'])
    failures = []
    counts = Counter()
    orders = set()
    client_hints = defaultdict(list)
    cycles = Counter()
    phases = {}
    negotiated = Counter()
    report = []

    def equal(actual, expected, label):
        counts['assertions'] += 1
        if actual != expected:
            failures.append({'check': label, 'actual': actual, 'expected': expected})

    for path in capture_paths:
        records = json.loads(path.read_bytes())
        assert records, f'Empty capture: {path}'
        for r in sorted(records, key=lambda x: x['at_ms']):
            label = str(path.name) + r['path'] + '/' + str(r['conn'])
            op, version, phase = r['path'].strip('/').split('/')
            case = (path.name, op)
            if phase == 'warm' and phases.get(case) != 'warm':
                cycles[case] += 1
            phases[case] = phase
            negotiated[(version, bool(r.get('resumed')))] += 1
            counts['requests'] += 1
            equal(r['proto'], 'h2', label + ' HTTP/2')
            equal(r['tls_version'], 0x303 if '/12/' in r['path'] else 0x304, label + ' negotiated TLS')
            ciphers, order, ext = hello(r['client_hello'])
            counts['resumed' if r.get('resumed') else 'fresh'] += 1
            equal(plain(ciphers), expected_ciphers, label + ' ciphers')
            equal(plain(u16(vector(ext[10]))), expected_groups, label + ' groups')
            equal(u16(vector(ext[13])), expected_sigs, label + ' signatures')
            equal(plain(u16(ext[43][1:])), [0x304, 0x303], label + ' supported TLS')
            equal(names(ext[16]), ['h2', 'http/1.1'], label + ' ALPN')
            equal(names(ext[17613]), ['h2'], label + ' new ALPS')
            equal(ext[27].hex(), '020002', label + ' Brotli')
            equal(ext[51764].hex(), f['tls_trust_anchors_hex_data'], label + ' trust anchors')
            equal(ext[65281].hex(), '00', label + ' renegotiation_info')
            equal(ext[5].hex(), '0100000000', label + ' status_request')
            equal(ext[18], b'', label + ' SCT')
            equal(ext[23], b'', label + ' EMS')
            equal(ext[11].hex(), '0100', label + ' point format')
            equal(ext[45].hex(), '0101', label + ' PSK mode')
            equal(set(plain(order)) - {41}, expected_exts, label + ' extension set')
            equal(sum(map(grease, ciphers)), 1, label + ' cipher GREASE')
            equal(sum(map(grease, order)), 2, label + ' extension GREASE')
            equal(35 in ext, True, label + ' session_ticket retained')
            equal(65037 in ext, True, label + ' ECH offered')
            shares = vector(ext[51])
            share_groups = []
            while shares:
                group, size = struct.unpack('>HH', shares[:4])
                assert len(shares) >= size + 4
                share_groups.append(group)
                shares = shares[size + 4:]
            equal(len(share_groups), f['tls_key_shares_limit'], label + ' key shares count')
            equal(plain(share_groups), expected_groups[:2], label + ' key shares groups')
            orders.add(tuple(v for v in plain(order) if v != 41))
            opening = r['h2_opening']
            settings = next(x['settings'] for x in opening if x['type'] == 'SETTINGS' and 'ACK' not in x.get('flags', []))
            equal(settings, f['http2_settings'].split(';'), label + ' H2 settings')
            window = next(x['increment'] for x in opening if x['type'] == 'WINDOW_UPDATE' and x['stream'] == 0)
            equal(window, f['http2_window_update'], label + ' H2 window')
            equal(r['h2_priority'], {'flag': True, 'weight': 256, 'depends_on': 0, 'exclusive': True}, label + ' H2 priority')
            headers = dict(line.split(': ', 1) for line in r['headers'])
            equal([h.split(': ', 1)[0] for h in r['headers'][:4]], [':method', ':authority', ':scheme', ':path'], label + ' pseudo headers')
            actual_order = [h.split(': ', 1)[0] for h in r['headers'][4:]]
            expected_order = [h.lower() for h in f['sec_fetch_mode_header_order']['navigate'] if h.lower() in headers]
            equal(actual_order, expected_order, label + ' header order')
            for entry in f['http_headers']:
                key, value = entry.split(': ', 1)
                if key.lower() != 'connection':
                    equal(headers.get(key.lower()), value, label + ' ' + key)
            if '/proof' in r['path'] or '/repeat' in r['path'] or '/reconnect-proof' in r['path']:
                for key, value in expected_hints.items():
                    if '#random-' not in value:
                        equal(headers.get(key), value, label + ' ' + key)
                    else:
                        equal(bool(headers.get(key)) and '#random-' not in headers[key], True, label + ' resolved ' + key)
                equal(headers.get('device-memory'), headers.get('sec-ch-device-memory'), label + ' paired memory')
                equal(headers.get('dpr'), headers.get('sec-ch-dpr'), label + ' paired DPR')
                equal(headers.get('viewport-width'), headers.get('sec-ch-viewport-width'), label + ' paired viewport')
                equal(headers.get('device-memory') in ['2', '4', '8'], True, label + ' memory range')
                equal(headers.get('dpr') in ['1', '1.25', '1.5', '2'], True, label + ' DPR range')
                viewport = headers.get('viewport-width', '') + 'x' + headers.get('sec-ch-viewport-height', '')
                equal(viewport in ['1280x720', '1366x768', '1440x900', '1536x864', '1920x1080'], True, label + ' viewport pair')
                network = '/'.join(headers.get(k, '') for k in ['ect', 'downlink', 'rtt'])
                equal(network in ['4g/10/50', '4g/5/75', '4g/2/100', '3g/0.75/300'], True, label + ' network tuple')
                hints = {k: headers.get(k) for k in expected_hints}
                client_hints[(op, cycles[case])].append(hints)
                report.append({'path': r['path'], 'run': cycles[case], 'connection': r['conn'], 'tls': r['tls_version'], 'hints': hints})
    equal(len(orders) > 1, f['tls_permute_extensions'], 'extension permutation')
    equal(counts['resumed'] > 0, True, 'session resumption observed')
    equal(set(client_hints), {('Settings', 1), ('Settings', 2), ('Configure', 1), ('Configure', 2)}, 'both forms checked twice')
    for (op, run), samples in client_hints.items():
        equal(len(samples), 6, f'{op} run {run}: both TLS versions and reconnect')
        equal(all(h == samples[0] for h in samples), True, f'{op} run {run}: all hints stable across TLS versions and reconnect')
    for version in ('12', '13'):
        for resumed in (False, True):
            equal(negotiated[(version, resumed)] > 0, True, f'TLS {version} resumed={resumed} observed')
    output = {'source': source.name, 'source_sha256': hashlib.sha256(source.read_bytes()).hexdigest(),
              'counts': dict(counts), 'extension_orders': len(orders), 'failures': failures, 'requests': report}
    target = capture_paths[0].parent / 'fundata-exact-wire-check.json'
    target.write_text(json.dumps(output, ensure_ascii=False, indent=2, default=lambda x: sorted(x) if isinstance(x, set) else x.hex()), encoding='utf-8')
    print(json.dumps({'counts': dict(counts), 'failures': len(failures), 'report': str(target)}))
    for item in failures[:12]:
        print(item)
    assert not failures, f'{len(failures)} wire mismatches; see {target}'


if __name__ == '__main__':
    check(Path(sys.argv[1]), [Path(arg) for arg in sys.argv[2:]])
