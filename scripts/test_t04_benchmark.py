import contextlib
import io
import json
import os
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch
from urllib.error import URLError

import t04_benchmark as benchmark


class BenchmarkTest(unittest.TestCase):
    def test_offline_never_calls_provider(self):
        with tempfile.TemporaryDirectory() as temp:
            out = Path(temp) / "plan"
            with patch.object(sys, "argv", ["t04", "--out", str(out)]), \
                    patch.object(benchmark, "generate") as generate, \
                    contextlib.redirect_stdout(io.StringIO()):
                self.assertEqual(benchmark.main(), 0)
                generate.assert_not_called()
            manifest = json.loads((out / "manifest.json").read_text())
            self.assertEqual([p["id"] for p in manifest["panels"]], ["P01", "P02", "P03"])
            self.assertTrue(all(p["status"] == "not_sent" for p in manifest["panels"]))
            self.assertEqual(list(out.iterdir()), [out / "manifest.json"])

    def test_live_rejects_budget_before_any_request(self):
        with tempfile.TemporaryDirectory() as temp:
            out = Path(temp) / "run"
            argv = ["t04", "--out", str(out), "--execute", "--budget-fen", "35",
                    "--hero", "hero.png", "--cat", "cat.png"]
            with patch.object(sys, "argv", argv), patch.dict(os.environ, {"ARK_API_KEY": "test-key"}), \
                    patch.object(benchmark, "generate") as generate, contextlib.redirect_stderr(io.StringIO()):
                with self.assertRaises(SystemExit):
                    benchmark.main()
                generate.assert_not_called()
            self.assertFalse(out.exists())

    def test_ambiguous_failure_stops_without_retry_or_key_in_report(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            out = root / "run"
            hero, cat = root / "hero.png", root / "cat.png"
            hero.write_bytes(b"\x89PNG\r\n\x1a\nmock-hero")
            cat.write_bytes(b"\x89PNG\r\n\x1a\nmock-cat")
            argv = ["t04", "--out", str(out), "--execute", "--budget-fen", "36",
                    "--hero", str(hero), "--cat", str(cat)]
            with patch.object(sys, "argv", argv), patch.dict(os.environ, {"ARK_API_KEY": "test-key"}), \
                    patch.object(benchmark, "generate", side_effect=URLError("timeout")) as generate, \
                    contextlib.redirect_stdout(io.StringIO()):
                self.assertEqual(benchmark.main(), 1)
                generate.assert_called_once()
                self.assertEqual(len(generate.call_args.args[0]["image"]), 2)
            raw = (out / "manifest.json").read_text()
            self.assertNotIn("test-key", raw)
            self.assertNotIn("data:image/", raw)
            self.assertEqual([p["status"] for p in json.loads(raw)["panels"]],
                             ["failed_outcome_unknown", "not_sent", "not_sent"])


if __name__ == "__main__":
    unittest.main()
