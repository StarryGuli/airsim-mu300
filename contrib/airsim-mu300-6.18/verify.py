"""Offline audit of the pinned, pre-power-change ARM64 build. Never runs target code."""
import argparse
import gzip
import hashlib
import io
import json
import re
import shutil
import struct
import subprocess
import tarfile
import tempfile
import zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
CONFIG = '10d31850767b06e6fb7d5f115ad780efecfe7ef45eeebceff750d383e4a6a906'
STOCK = '5bb2724a1a872740eefb451000d2989cc53dee8f4633771066a98b99a5f0aeeb'
DSP = '9a3cfe932aa53a45928de015ab40b3ad93f08c452bb928c39151969b641895e0'
AUDIO = '1b041a4eb3b641932fea25091003c8d69a1f85a7e0faa7f0c60d3e82af8acb9b'


def sha(data):
    return hashlib.sha256(data).hexdigest()


def require(condition, reason):
    if not condition:
        raise ValueError(reason)


def pinned(path, digest):
    data = path.read_bytes()
    require(sha(data) == digest, f'Wrong SHA-256 for {path.name}')
    return data


def config(raw):
    lines = sorted(line for line in raw.splitlines() if line.startswith((b'CONFIG_', b'# CONFIG_')))
    require(sha(b'\n'.join(lines) + b'\n') == CONFIG and
            b'# CONFIG_MODVERSIONS is not set' in lines, 'Kernel configuration differs')


def exports(image):
    # Only for DSP above. These are the name fields in both consecutive ARM64
    # PREL32 export tables (12 bytes per entry), not an arbitrary string search.
    result = set()
    for pos in range(0xea7de4, 0xec7d7c, 12):
        name = pos + struct.unpack_from('<i', image, pos)[0]
        symbol = image[name:name+160].split(b'\0')[0].decode('ascii')
        require(re.fullmatch('[a-zA-Z0-9_]+', symbol) and symbol not in result, 'Bad ksymtab')
        result.add(symbol)
    require(len(result) == 10914, 'Incomplete export table')
    return result


def symbols(path):
    data = path.read_bytes()
    require(data[:6] == b'\x7fELF\x02\x01' and data[16:20] == b'\x01\0\xb7\0' and
            data.count(b'vermagic=6.18.67 SMP mod_unload aarch64\x00') == 1, path.name)
    nm = shutil.which('aarch64-elf-nm') or shutil.which('aarch64-linux-gnu-nm') or 'nm'
    lines = subprocess.check_output([nm, str(path)], text=True).splitlines()
    return ({x.split()[-1][10:] for x in lines if ' __ksymtab_' in x},
            {x.split()[-1] for x in lines if x.strip().startswith('U ')})


def dsp_image(work):
    # Retain the exact reviewed build even after CI artifacts expire.
    if (work/'Image').exists():
        return pinned(work/'Image', DSP)
    delta = gzip.decompress(pinned(Path(__file__).with_name('dsp-image.xor.gz'),
                                  'a62519e2365790c8cd9974f5f212735f19fc533d7b93343528b3eaf62f463278'))
    pinned_bundle = pinned(work/'kernel.tgz', STOCK)
    with tarfile.open(fileobj=io.BytesIO(pinned_bundle)) as tar:
        base = tar.extractfile('./Image').read()[0x180000:]
    require(len(base) == len(delta), 'Mismatched DSP delta')
    image = bytes(x ^ y for x, y in zip(base, delta))
    require(sha(image) == DSP, 'Reconstructed kernel digest mismatch')
    return image


def audit(work, out):
    image = dsp_image(work)
    config(zlib.decompress(image[image.index(b'IKCFG_ST')+8:], 31))
    require(b'AirSIM DSP: reserved 9 MiB at 0xaf700000' in image, 'DSP marker missing')
    banner, = re.findall(rb'Linux version 6\.18\.67 [^\0]+#1 SMP [^\0]+\n', image)
    stock = bytearray(gzip.decompress(pinned(work/'kernel.tgz', STOCK)))
    providers = {}
    with tarfile.open(fileobj=io.BytesIO(stock)) as tar:
        config(tar.extractfile('./kernel.config').read())
        h = tar.getmember('./Image')
        offset = h.offset_data + 0x180000
        require(h.size == 0x180000 + len(image) and stock[offset:offset+64] == image[:64],
                'LK wrapper or Image size mismatch')
        stock[offset:offset+len(image)] = image
        for name in ['sipc-core.ko', 'snd-pcm.ko', 'snd-timer.ko']:
            providers[name] = tar.extractfile('./modules/'+name).read()
    audio = pinned(ROOT/'third_party/audio-6.18.67.tar.gz', AUDIO)
    pinned(ROOT/'third_party/mu300-audio-f90c976.tar.gz',
           '1a90700c4152aabeeafedda292c0b0031a27d6045d3d444347fb932481dc05be')
    candidates = {}
    with tarfile.open(fileobj=io.BytesIO(audio)) as tar:
        for entry in tar:
            if entry.isdir() and entry.name == 'modules':
                continue
            require(entry.isfile() and re.fullmatch(r'modules/(KERNEL|[\w.-]+\.ko)',entry.name), entry.name)
            candidates[entry.name.split('/')[1]] = tar.extractfile(entry).read()
    require(candidates.pop('KERNEL') == f'KEY=6.18\nKREL=6.18.67\nCONFIG={CONFIG}\nTAG=v2026.12.08.1\n'.encode(),
            'Candidate metadata mismatch')
    require(len(candidates) == 25 and 'audio_reserve.ko' in candidates, 'Incomplete module set')
    available = exports(image)
    imports = {}
    with tempfile.TemporaryDirectory() as tmp:
        for name, data in {**providers, **candidates}.items():
            path = Path(tmp)/name
            path.write_bytes(data)
            public, needed = symbols(path)
            require(not available.intersection(public), f'Duplicate exports in {name}')
            available.update(public)
            if name in candidates:
                imports[name] = needed
    all_names = set().union(*imports.values())
    require(len(all_names) == 500 and not all_names-available, f'Unresolved imports: {sorted(all_names-available)}')
    report = dict(image_sha256=DSP, stock_sha256=STOCK, config_sha256=CONFIG,
                  proc_version_sha256=sha(banner), tar_sha256=sha(stock),
                  modules_sha256=AUDIO, module_count=len(imports), unique_imports=len(all_names),
                  imports_checked=sum(map(len, imports.values())), modversions=False,
                  providers={k:sha(v) for k,v in providers.items()}, hardware_verified=False)
    require(report == json.loads(Path(__file__).with_name('audit.json').read_text()), 'Audit differs')
    if out:
        require(out.resolve() not in [(work/'kernel.tgz').resolve(), (work/'Image').resolve()], 'Would overwrite input')
        with out.open('xb') as raw, gzip.GzipFile(filename='', mode='wb', compresslevel=9, fileobj=raw, mtime=0) as gz:
            gz.write(stock)
    return report


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('inputs', type=Path, help='Directory with kernel.tgz and optional raw Image')
    parser.add_argument('--output', type=Path, help='Optional DSP kernel bundle for manual testing')
    args = parser.parse_args()
    print(json.dumps(audit(args.inputs, args.output), indent=2))
