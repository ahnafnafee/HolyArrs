"""The release guard that stops a version whose language packs are not in the signed list."""
import base64
import importlib.util
import json
from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parents[3]
spec = importlib.util.spec_from_file_location("check_pack_list", ROOT / "deploy" / "check_pack_list.py")
guard = importlib.util.module_from_spec(spec)
spec.loader.exec_module(guard)


def signed(entries):
    return json.dumps({"payload": base64.b64encode(json.dumps({"entries": entries}).encode()).decode()}).encode()


class CheckPackListTest(unittest.TestCase):
    def test_all_listed(self):
        raw = signed([{"id": "lang-de", "version": "1.4.0"}, {"id": "lang-fr", "version": "1.4.0"}])
        self.assertEqual(guard.missing(raw, "1.4.0", ["de", "fr"]), [])

    def test_version_without_packs_is_caught(self):
        raw = signed([{"id": "lang-de", "version": "1.3.6"}, {"id": "lang-fr", "version": "1.3.6"}])
        self.assertEqual(guard.missing(raw, "1.3.11", ["de", "fr"]), ["de", "fr"])

    def test_one_language_missing(self):
        raw = signed([{"id": "lang-de", "version": "1.4.0"}])
        self.assertEqual(guard.missing(raw, "1.4.0", ["de", "fr"]), ["fr"])

    def test_plugin_entries_are_ignored(self):
        raw = signed([{"id": "tailscale", "version": "1.4.0"}])
        self.assertEqual(guard.missing(raw, "1.4.0", ["de"]), ["de"])

    def test_languages_come_from_the_app(self):
        langs = guard.app_languages(ROOT / "app" / "backend" / "internal" / "plugins" / "languages.go")
        self.assertIn("de", langs)
        self.assertNotIn("en", langs)
        self.assertEqual(len(langs), len(set(langs)))


if __name__ == "__main__":
    unittest.main()
