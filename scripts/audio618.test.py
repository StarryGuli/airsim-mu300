"""No device access. Exercise actual package scripts against a fake OpenWrt tree."""
import importlib.util
import json
import re
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
spec = importlib.util.spec_from_file_location('setup_tests', Path(__file__).with_name('complete-install.test.py'))
base = importlib.util.module_from_spec(spec)
spec.loader.exec_module(base)
audit = json.loads((ROOT/'contrib/airsim-mu300-6.18/audit.json').read_text())


class Mainline(base.Setup):
    def setUp(self):
        super().setUp()
        self.write('/mock/uname', '#!/bin/sh\necho 6.18.67\n', True)
        self.state = self.state.with_name(self.state.name+'-6.18.67')
        self.bundle = self.write('/usr/lib/airsim/deps/audio-6.18.67.tar.gz',
                                 (ROOT/'third_party/audio-6.18.67.tar.gz').read_bytes())
        self.write('/mock/dmesg', '#!/bin/sh\necho "AirSIM DSP: reserved 9 MiB at 0xaf700000"\n', True)
        self.write('/opt/mu300/bin/mu300-device', '#!/bin/sh\necho u30air\n', True)
        self.write('/proc/version', 'fixture')
        for name in audit['providers']:
            self.write('/lib/modules/6.18.67/'+name, name)
        self.next_boot()

    def profile(self, **kwargs):
        return base.Profile.profile(self, kernel='6.18.67', **kwargs)

    def test_identity(self):
        self.assertEqual(self.profile(calls='OK\r').returncode,0)
        self.assertNotEqual(self.profile(config='CONFIG_UNKNOWN=y\n').returncode,0)
        self.assertNotEqual(self.profile(calls='+CLCC: active\r\nOK\r').returncode,0)
        self.write('/opt/mu300/bin/mu300-device','#!/bin/sh\necho f50\n',True)
        self.assertNotEqual(self.profile().returncode,0)
        self.write('/opt/mu300/bin/mu300-device','#!/bin/sh\necho u30air\n',True)
        self.write('/proc/version','stock')
        self.assertNotEqual(self.profile().returncode,0)

    def test_reservation(self):
        self.write('/sys/module/audio_reserve/parameters/missing','1')
        self.assertNotEqual(self.profile().returncode,0)
        self.next_boot()
        self.write('/sys/module/audio_reserve/parameters/ranges','mismatch')
        self.assertNotEqual(self.profile().returncode,0)
        self.next_boot()
        self.write('/mock/dmesg','#!/bin/sh\nexit 1\n',True)
        self.assertNotEqual(self.profile().returncode,0)

    def test_modules_and_override(self):
        self.write('/lib/modules/6.18.67/sipc-core.ko','different')
        self.assertNotEqual(self.profile().returncode,0)
        self.write('/lib/modules/6.18.67/sipc-core.ko','sipc-core.ko')
        self.write('/etc/airsim/prepare.local','custom')
        self.assertNotEqual(self.profile().returncode,0)

    def test_setup(self):
        previous=self.write('/mnt/mu300-disk/extra/.airsim-complete-install/status','ready')
        self.write('/usr/lib/airsim/prepare-618', '#!/bin/sh\necho private >> "$EVENT_LOG"\nexit "${PREPARE_FAIL:-0}"\n',True)
        self.assertEqual(self.run_setup('--resume').returncode,0)
        self.assertFalse(self.state.exists())
        result=self.run_setup(DOWNLOAD_FAIL='1')
        self.assertEqual(result.returncode,0,result.stderr)
        self.assertEqual(self.status(),'ready')
        self.assertFalse(self.ext.exists())
        self.assertIn('private', (self.root/'events').read_text())
        self.assertNotEqual(self.run_setup(PREPARE_FAIL='1').returncode,0)
        self.assertEqual(self.status(),'failed')
        self.bundle.write_bytes(b'broken')
        self.assertNotEqual(self.run_setup().returncode,0)
        self.assertEqual(previous.read_text(),'ready')

    def test_private_prepare(self):
        folder='/usr/lib/airsim/audio618/'
        for cmd in ['amixer','aplay','arecord','insmod','modprobe']:
            self.write('/mock/'+cmd,'#!/bin/sh\nexit 1\n',True)
        for blob in ['agdsp.bin','audio_structure','dsp_vbc','cvs']:
            self.write('/lib/firmware/'+blob,'fixture')
        for n in range(25):
            self.write(folder+f'modules/6.18.67/{n}.ko','fixture')
        self.write(folder+'manifest',base.sha(b'fixture')+'  modules/6.18.67/0.ko\n')
        self.write(folder+'bin/mu300-audio-dsp','''#!/bin/sh
echo "$1" >> "$EVENT_LOG"
case "$1" in
 drivers) echo "$FIXTURE_ROOT/usr/lib/airsim/audio618/modules/6.18.67";;
 start) exit "${START_FAIL:-0}";;
esac
''', True)
        (self.root/'run').mkdir()
        self.write('/proc/asound/cards','sprdphone-sc2730')
        self.write('/proc/asound/pcm','FE_ST_VOICE_PCM_P\nFE_ST_DUMP\n')
        text=(ROOT/'packaging/openwrt/prepare-618').read_text().replace(
            base.sha((ROOT/'contrib/airsim-mu300-6.18/manifest').read_bytes()),
            base.sha((self.root/(folder+'manifest').lstrip('/')).read_bytes()))
        text=re.sub('^export PATH=.*$', 'export PATH="'+str(self.root/'mock')+':$PATH"', self.redirect(text),flags=re.M)
        self.write('/usr/lib/airsim/prepare-618',text,True)
        self.write('/sys/module/audio_reserve/parameters/missing','1')
        self.assertNotEqual(self.run_setup().returncode,0)
        self.assertNotIn('start', (self.root/'events').read_text())
        self.next_boot()
        self.assertNotEqual(self.run_setup(START_FAIL='1').returncode,0)
        self.assertFalse((self.root/'run/airsim-618-prepared').exists())
        result=self.run_setup()
        self.assertEqual(result.returncode,0,result.stderr)
        self.assertTrue((self.root/'run/airsim-618-prepared').exists())
        self.write('/proc/asound/pcm','FE_ST_DUMP')
        self.assertNotEqual(self.run_setup().returncode,0)
        self.write('/proc/asound/pcm','FE_ST_DUMP\nFE_ST_VOICE_PCM_P')
        self.write(folder+'modules/6.18.67/0.ko','wrong')
        self.assertNotEqual(self.run_setup().returncode,0)


if __name__ == '__main__':
    suite=unittest.TestSuite(Mainline(n) for n in vars(Mainline) if n.startswith('test_'))
    raise SystemExit(not unittest.TextTestRunner(verbosity=2).run(suite).wasSuccessful())
