#!/usr/bin/env python3
"""Tests for scripts/generate_site_release.py (stdlib unittest, no deps)."""

from __future__ import annotations

import json
import re
import tempfile
import unittest
from pathlib import Path

import generate_site_release as gen

REPO_ROOT = Path(__file__).resolve().parent.parent


class GenerateSiteReleaseTests(unittest.TestCase):
    def test_read_version_from_repo_config(self) -> None:
        version = gen.read_version(REPO_ROOT / "ha-addon" / "config.yaml")
        self.assertRegex(version, r"^\d+\.\d+\.\d+$")

    def test_normalize_display(self) -> None:
        self.assertEqual(gen.normalize_display("0.5.0"), "v0.5.0")
        self.assertEqual(gen.normalize_display("v0.5.0"), "v0.5.0")
        with self.assertRaises(ValueError):
            gen.normalize_display("latest")

    def test_parse_changelog_matching_version(self) -> None:
        version = gen.read_version(REPO_ROOT / "ha-addon" / "config.yaml")
        parsed = gen.parse_changelog(REPO_ROOT / "CHANGELOG.md", version)
        self.assertTrue(parsed["highlights"], "expected highlights for current version")
        self.assertTrue(
            parsed["date"] is None or re.fullmatch(r"\d{4}-\d{2}-\d{2}", parsed["date"])
        )
        for item in parsed["highlights"]:
            self.assertNotIn("](", item, "markdown links should be stripped")
            self.assertNotIn("**", item)

    def test_build_release_offline_matches_config(self) -> None:
        data = gen.build_release(
            config_path=REPO_ROOT / "ha-addon" / "config.yaml",
            changelog_path=REPO_ROOT / "CHANGELOG.md",
            fetch_github=False,
            token=None,
        )
        gen.validate_payload(data)
        self.assertEqual(
            data["version"],
            gen.read_version(REPO_ROOT / "ha-addon" / "config.yaml"),
        )
        self.assertEqual(data["versionDisplay"], f"v{data['version']}")
        self.assertTrue(
            data["releaseUrl"].startswith(
                "https://github.com/CTM-Labs/panya-charge-oss/releases"
            )
        )
        self.assertEqual(data["source"], "changelog")

    def test_committed_site_release_matches_config(self) -> None:
        version = gen.read_version(REPO_ROOT / "ha-addon" / "config.yaml")
        data = json.loads((REPO_ROOT / "site" / "release.json").read_text(encoding="utf-8"))
        gen.validate_payload(data)
        self.assertEqual(data["version"], version)
        self.assertEqual(data["versionDisplay"], f"v{version}")

    def test_parse_synthetic_changelog(self) -> None:
        changelog = """# Changelog

## [1.2.3](https://example.com/compare) (2026-01-02)

### Features

* **savings:** report estimated money savings ([#1](https://example.com/1)) ([abc1234](https://example.com/c))

### Documentation

* update readme ([#2](https://example.com/2))

## [1.2.2](https://example.com/compare) (2026-01-01)

### Bug Fixes

* older fix
"""
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "CHANGELOG.md"
            path.write_text(changelog, encoding="utf-8")
            parsed = gen.parse_changelog(path, "1.2.3")
        self.assertEqual(parsed["date"], "2026-01-02")
        self.assertEqual(
            parsed["highlights"],
            ["savings: report estimated money savings"],
        )

    def test_clean_bullet_strips_noise(self) -> None:
        raw = (
            "**webui:** show configured OCPP path "
            "([#56](https://github.com/CTM-Labs/panya-charge-oss/issues/56)) "
            "([2f5707a](https://github.com/CTM-Labs/panya-charge-oss/commit/2f5707a))"
        )
        self.assertEqual(
            gen.clean_bullet(raw),
            "webui: show configured OCPP path",
        )

    def test_write_and_roundtrip(self) -> None:
        data = gen.build_release(
            config_path=REPO_ROOT / "ha-addon" / "config.yaml",
            changelog_path=REPO_ROOT / "CHANGELOG.md",
            fetch_github=False,
            token=None,
        )
        with tempfile.TemporaryDirectory() as tmp:
            out = Path(tmp) / "release.json"
            gen.write_json(out, data)
            loaded = json.loads(out.read_text(encoding="utf-8"))
        gen.validate_payload(loaded)
        self.assertEqual(loaded["version"], data["version"])


if __name__ == "__main__":
    unittest.main()
