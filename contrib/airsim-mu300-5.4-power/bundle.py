#!/usr/bin/env python3
"""Build an OFFLINE candidate only. No boot image creation or device I/O."""
import argparse
import hashlib
import io
import json
from pathlib import Path
import runpy
import subprocess
import tarfile
import tempfile

module = runpy.run_path(str(Path(__file__).resolve().parents[2] /
                            'scripts/openwrt-audio-abi.py'))['module']
STOCK = '01a29c853be8bf202a2f1d3c47cb434c5cabb53ce23137646fd4380242d8e1b2'
MOD = './modules-u30air/sqc_bq2560x.ko'
EARLY = 'linux-modules/u30air/sqc_bq2560x.ko'
RAM = './ramdisk-generic.lz4'
META = './ramdisk-generic.json'


def sha(data):
    return hashlib.sha256(data).hexdigest()


def require(ok, msg):
    if not ok:
        raise ValueError(msg)


def check_abi(stock, candidate, imports):
    refs = {}
    with tempfile.TemporaryDirectory() as tmp:
        path = Path(tmp) / 'reference.ko'
        for name, data in stock.items():
            if not name.endswith('.ko'):
                continue
            path.write_bytes(data)
            magic, symbols = module(path)
            for sym, crc in symbols.items():
                require(refs.setdefault(sym, crc) == crc, 'conflicting CRC ' + sym)
            if name == MOD:
                expected = magic
    magic, used = module(candidate)
    require(magic == expected and magic.split()[0] == '5.4.254-gb50db5b6224c', 'ABI mismatch')
    undefined = {line.split()[-1] for line in imports.read_text().splitlines() if line.strip()}
    require(used.keys() == undefined | {'module_layout'}, 'unversioned or missing imports')
    for sym, crc in used.items():
        require(refs.get(sym) == crc, 'unknown or changed CRC ' + sym)
    require('sprd_tcpm_update_sink_capabilities' in used and
            b'u30air_3a\0' in candidate.read_bytes(), 'missing U30 PD feature')
    print(magic, len(used), 'version records matched')


def replace_early(data, old, new):
    pos = 0
    found = False
    result = bytearray()
    while True:
        start = pos
        header = data[pos:pos + 110]
        require(header[:6] == b'070701', 'unexpected CPIO format')
        size = int(header[54:62], 16)
        length = int(header[94:102], 16)
        name = data[pos + 110:pos + 109 + length].decode()
        body = (pos + 110 + length + 3) & ~3
        pos = (body + size + 3) & ~3
        if name == EARLY:
            require(not found and data[body:body + size] == old, 'unexpected early charger')
            found = True
            result.extend(header[:54] + b'%08x' % len(new) + data[start + 62:body])
            result.extend(new)
            result.extend(bytes(-len(new) % 4))
        else:
            result.extend(data[start:pos])
        if name == 'TRAILER!!!':
            require(found and pos == len(data), 'unexpected ramdisk layout')
            return bytes(result)


def files(tar):
    return {e.name: tar.extractfile(e).read() for e in tar if e.isfile()}


def build(source, folder, output):
    raw = source.read_bytes()
    require(sha(raw) == STOCK, 'not the pinned modules.tar.gz')
    candidate = folder / 'sqc_bq2560x.ko'
    with tarfile.open(fileobj=io.BytesIO(raw), mode='r:gz') as tar:
        original = files(tar)
        check_abi(original, candidate, folder / 'imports.txt')
        changed = original.copy()
        changed[MOD] = candidate.read_bytes()
        meta = json.loads(original[META])
        require(sha(original[RAM]) == meta['sha256'], 'ramdisk digest')
        cpio = subprocess.check_output(['lz4', '-dc'], input=original[RAM])
        modified = replace_early(cpio, original[MOD], changed[MOD])
        changed[RAM] = subprocess.check_output(['lz4', '-l', '-9', '-c'], input=modified)
        meta.update(sha256=sha(changed[RAM]), size=len(changed[RAM]))
        changed[META] = (json.dumps(meta, indent=2) + '\n').encode()
        with tarfile.open(output, 'x:gz') as result:
            for member in tar.getmembers():
                body = changed.get(member.name)
                if body is not None:
                    member.size = len(body)
                result.addfile(member, io.BytesIO(body) if body is not None else None)
    with tarfile.open(output, 'r:gz') as result:
        actual = files(result)
    require(actual == changed, 'archive readback failed')
    require({k for k in actual if actual[k] != original[k]} == {MOD, RAM, META},
            'unexpected payload changes')
    unpacked = subprocess.check_output(['lz4', '-dc'], input=actual[RAM])
    require(replace_early(unpacked, actual[MOD], original[MOD]) == cpio, 'ramdisk drift')
    print('unchanged Image', sha(actual['./Image']))
    print('sqc_bq2560x.ko', sha(actual[MOD]))
    print('offline candidate', sha(output.read_bytes()))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('stock', type=Path)
    parser.add_argument('build_dir', type=Path)
    parser.add_argument('output', type=Path)
    args = parser.parse_args()
    build(args.stock, args.build_dir, args.output)
