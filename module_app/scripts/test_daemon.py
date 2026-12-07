"""No modem, provider or network is used in these transport/provisioning tests."""
import importlib.util
import os
from pathlib import Path
import sys
import types
import unittest
from unittest.mock import patch
sys.modules.setdefault('serial', types.SimpleNamespace())
spec = importlib.util.spec_from_file_location('tracker_daemon', Path(__file__).with_name('daemon.py'))
daemon = importlib.util.module_from_spec(spec)
spec.loader.exec_module(daemon)

class Client:
    def __init__(self, **kwargs): self.tls = False; self.connected = False
    def username_pw_set(self, user, password): pass
    def max_queued_messages_set(self, value): pass
    def reconnect_delay_set(self, **kwargs): pass
    def tls_set(self, **kwargs): self.tls = True
    def connect(self, *args): self.connected = True
    def loop_start(self): pass

class TransportTests(unittest.TestCase):
    def device(self, host='localhost', secret=''):
        return daemon.Simcom7670Daemon('/unused',115200,'DEVICE',secret,host,2354)
    def test_environment_credential_is_used_without_auto_placeholder(self):
        with patch.dict(os.environ, {'TRACKER_DEVICE_SECRET':'x'*64}, clear=True):
            self.assertEqual(self.device().secret,'x'*64)
            self.assertEqual(self.device(secret='AUTO').secret,'x'*64)
    def test_unprovisioned_agent_is_rejected(self):
        with patch.dict(os.environ, {}, clear=True):
            with self.assertRaises(ValueError): self.device()
    def test_tls_is_on_by_default_and_plaintext_cannot_escape_loopback(self):
        client=Client()
        with patch.dict(os.environ, {'TRACKER_DEVICE_SECRET':'x'*64}, clear=True), patch.object(daemon,'mqtt',types.SimpleNamespace(Client=lambda **kwargs:client)):
            self.device(host='broker.example').connect_mqtt()
            self.assertTrue(client.tls)
            self.assertTrue(client.connected)
        client=Client()
        with patch.dict(os.environ, {'TRACKER_DEVICE_SECRET':'x'*64,'TRACKER_ALLOW_INSECURE_DEVELOPMENT':'true'},clear=True), patch.object(daemon,'mqtt',types.SimpleNamespace(Client=lambda **kwargs:client)):
            with self.assertRaises(RuntimeError): self.device(host='broker.example').connect_mqtt()
            self.assertFalse(client.connected)
    def test_no_fix_is_explicit_and_coordinates_preserve_hemisphere(self):
        d=self.device(secret='x'*64)
        self.assertFalse(d.parse_gnss_info('+CGNSSINFO: ,,,,,,,,,,,,,,,')['has_fix'])
        fix=d.parse_gnss_info('+CGNSSINFO: 3,8,0,0,0117.18334,S,03649.03338,E,171026,100000,1500,0,0,1,1,1')
        self.assertTrue(fix['has_fix'])
        self.assertAlmostEqual(fix['lat'],-1.286389,places=5)
        self.assertAlmostEqual(fix['lng'],36.817223,places=5)

if __name__=='__main__': unittest.main()
