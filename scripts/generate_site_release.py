#!/usr/bin/env python3
"""Generate site/release.json from ha-addon/config.yaml and CHANGELOG.md.

Dependency-free (Python 3 stdlib only). Designed for:
  - local static previews (committed fallback)
  - GitHub Pages deploy (regenerated before upload-pages-artifact)

Optional: when --github-release is passed (or GENERATE_SITE_RELEASE_FETCH=1),
attempt to enrich date/highlights from the matching GitHub Release API response.
Failures fall back cleanly to CHANGELOG.md so offline/local runs always work.

Usage:
  python3 scripts/generate_site_release.py
  python3 scripts/generate_site_release.py --out site/release.json
  python3 scripts/generate_site_release.py --check   # validate without writing
"""

from __future__ import annotations

import argparse
import json
import os
import re
import sys
import urllib.error
import urllib.request
from pathlib import Path
from typing import Any

REPO_ROOT = Path(__file__).resolve().parent.parent
DEFAULT_CONFIG = REPO_ROOT / "ha-addon" / "config.yaml"
DEFAULT_CHANGELOG = REPO_ROOT / "CHANGELOG.md"
DEFAULT_OUT = REPO_ROOT / "site" / "release.json"

RELEASES_FALLBACK = "https://github.com/CTM-Labs/panya-charge-oss/releases"
RELEASE_URL_TMPL = "https://github.com/CTM-Labs/panya-charge-oss/releases/tag/v{version}"
GITHUB_API_RELEASE = (
    "https://api.github.com/repos/CTM-Labs/panya-charge-oss/releases/tags/v{version}"
)

VERSION_RE = re.compile(
    r'^version:\s*["\']?(?P<ver>\d+\.\d+\.\d+)["\']?\s*$', re.MULTILINE
)
# Keep a Changelog heading forms:
#   ## [0.5.0](...) (2026-12-18)
#   ## 0.5.0
#   ## [0.5.0] - 2026-12-18
HEADING_RE = re.compile(
    r"^##\s+(?:\[(?P<bracked>\d+\.\d+\.\d+)\](?P<link>\([^)]*\))?|"
    r"(?P<plain>\d+\.\d+\.\d+))"
    r"(?:\s*[—–-]\s*(?P<date_dash>\d{4}-\d{2}-\d{2}))?"
    r"(?:\s+\((?P<date_paren>\d{4}-\d{2}-\d{2})\))?"
    r"\s*$",
    re.MULTILINE,
)
BULLET_RE = re.compile(r"^\*\s+(?P<body>.+?)\s*$")
SECTION_RE = re.compile(r"^###\s+(?P<name>.+?)\s*$")
MD_LINK_RE = re.compile(r"\[([^\]]+)\]\([^)]+\)")
MD_BOLD_RE = re.compile(r"\*\*([^*]+)\*\*")
TRAILING_SHA_RE = re.compile(r"\s*\([0-9a-f]{7,40}\)\s*$", re.IGNORECASE)
TRAILING_CLOSES_RE = re.compile(r",?\s*closes\s+#\d+\s*$", re.IGNORECASE)
ISSUE_REF_RE = re.compile(r"\s*\(#\d+\)")

# Prefer user-facing change categories; skip pure docs/chore noise by default.
PREFERRED_SECTIONS = ("Features", "Bug Fixes", "Fixes", "Added", "Changed", "Fixed")
SKIP_SECTIONS = ("Documentation", "Refactoring", "Chore", "Chores", "CI", "Tests")
MAX_HIGHLIGHTS = 6


def read_version(config_path: Path) -> str:
    text = config_path.read_text(encoding="utf-8")
    match = VERSION_RE.search(text)
    if not match:
        raise ValueError(f"No version: field found in {config_path}")
    return match.group("ver")


def normalize_display(version: str) -> str:
    v = version.strip()
    if v.startswith("v") or v.startswith("V"):
        v = v[1:]
    if not re.fullmatch(r"\d+\.\d+\.\d+", v):
        raise ValueError(f"Unexpected version format: {version!r}")
    return f"v{v}"


def clean_bullet(raw: str) -> str:
    text = MD_LINK_RE.sub(r"\1", raw)
    text = MD_BOLD_RE.sub(r"\1", text)
    text = TRAILING_SHA_RE.sub("", text)
    text = TRAILING_CLOSES_RE.sub("", text)
    text = ISSUE_REF_RE.sub("", text)
    text = re.sub(r"\s+", " ", text).strip(" \t-")
    return text


def parse_changelog(changelog_path: Path, version: str) -> dict[str, Any]:
    text = changelog_path.read_text(encoding="utf-8")
    headings = list(HEADING_RE.finditer(text))
    target = None
    for match in headings:
        ver = match.group("bracked") or match.group("plain")
        if ver == version:
            target = match
            break
    if target is None:
        return {"date": None, "highlights": []}

    start = target.end()
    end = len(text)
    for match in headings:
        if match.start() > target.start():
            end = match.start()
            break
    block = text[start:end]
    date = target.group("date_paren") or target.group("date_dash")

    section = None
    by_section: dict[str, list[str]] = {}
    for line in block.splitlines():
        sec = SECTION_RE.match(line)
        if sec:
            section = sec.group("name").strip()
            by_section.setdefault(section, [])
            continue
        bullet = BULLET_RE.match(line)
        if not bullet or section is None:
            continue
        cleaned = clean_bullet(bullet.group("body"))
        if cleaned:
            by_section[section].append(cleaned)

    highlights: list[str] = []
    for name in PREFERRED_SECTIONS:
        for item in by_section.get(name, []):
            if item not in highlights:
                highlights.append(item)
            if len(highlights) >= MAX_HIGHLIGHTS:
                break
        if len(highlights) >= MAX_HIGHLIGHTS:
            break

    if not highlights:
        for name, items in by_section.items():
            if name in SKIP_SECTIONS:
                continue
            for item in items:
                if item not in highlights:
                    highlights.append(item)
                if len(highlights) >= MAX_HIGHLIGHTS:
                    break
            if len(highlights) >= MAX_HIGHLIGHTS:
                break

    return {"date": date, "highlights": highlights}


def parse_release_body(body: str) -> list[str]:
    """Extract highlight bullets from a GitHub Release markdown body."""
    if not body:
        return []
    section = None
    by_section: dict[str, list[str]] = {}
    for line in body.splitlines():
        sec = SECTION_RE.match(line)
        if sec:
            section = sec.group("name").strip()
            by_section.setdefault(section, [])
            continue
        bullet = BULLET_RE.match(line)
        if not bullet:
            continue
        # Release bodies sometimes omit ### headings; treat as Features.
        key = section or "Features"
        cleaned = clean_bullet(bullet.group("body"))
        if cleaned:
            by_section.setdefault(key, []).append(cleaned)

    highlights: list[str] = []
    for name in PREFERRED_SECTIONS:
        for item in by_section.get(name, []):
            if item not in highlights:
                highlights.append(item)
            if len(highlights) >= MAX_HIGHLIGHTS:
                return highlights
    if not highlights:
        for name, items in by_section.items():
            if name in SKIP_SECTIONS:
                continue
            for item in items:
                if item not in highlights:
                    highlights.append(item)
                if len(highlights) >= MAX_HIGHLIGHTS:
                    return highlights
    return highlights


def fetch_github_release(version: str, token: str | None) -> dict[str, Any] | None:
    url = GITHUB_API_RELEASE.format(version=version)
    headers = {
        "Accept": "application/vnd.github+json",
        "User-Agent": "panya-charge-oss-site-release-generator",
        "X-GitHub-Api-Version": "2022-11-28",
    }
    if token:
        headers["Authorization"] = f"Bearer {token}"
    req = urllib.request.Request(url, headers=headers, method="GET")
    try:
        with urllib.request.urlopen(req, timeout=12) as resp:
            payload = json.loads(resp.read().decode("utf-8"))
    except (urllib.error.URLError, urllib.error.HTTPError, TimeoutError, json.JSONDecodeError):
        return None
    if not isinstance(payload, dict):
        return None
    return payload


def build_release(
    *,
    config_path: Path,
    changelog_path: Path,
    fetch_github: bool,
    token: str | None,
) -> dict[str, Any]:
    version = read_version(config_path)
    display = normalize_display(version)
    parsed = parse_changelog(changelog_path, version)
    date = parsed["date"]
    highlights = list(parsed["highlights"])
    release_url = RELEASE_URL_TMPL.format(version=version)
    source = "changelog"

    if fetch_github:
        remote = fetch_github_release(version, token)
        if remote:
            source = "github+changelog"
            html_url = remote.get("html_url")
            if isinstance(html_url, str) and html_url.startswith(
                "https://github.com/CTM-Labs/panya-charge-oss/"
            ):
                release_url = html_url
            published = remote.get("published_at") or remote.get("created_at")
            if isinstance(published, str) and len(published) >= 10:
                date = published[:10]
            remote_highlights = parse_release_body(str(remote.get("body") or ""))
            if remote_highlights:
                highlights = remote_highlights

    if not highlights:
        highlights = [f"See the full release notes for {display}."]

    return {
        "version": version,
        "versionDisplay": display,
        "date": date,
        "highlights": highlights,
        "releaseUrl": release_url if release_url else RELEASES_FALLBACK,
        "source": source,
    }


def write_json(path: Path, data: dict[str, Any]) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(data, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")


def validate_payload(data: dict[str, Any]) -> None:
    required = ("version", "versionDisplay", "highlights", "releaseUrl")
    for key in required:
        if key not in data:
            raise ValueError(f"Missing required key: {key}")
    if not re.fullmatch(r"\d+\.\d+\.\d+", str(data["version"])):
        raise ValueError(f"Invalid version: {data['version']!r}")
    if data["versionDisplay"] != f"v{data['version']}":
        raise ValueError(
            f"versionDisplay {data['versionDisplay']!r} does not match version {data['version']!r}"
        )
    if not isinstance(data["highlights"], list) or not data["highlights"]:
        raise ValueError("highlights must be a non-empty list")
    url = str(data["releaseUrl"])
    if not (
        url.startswith("https://github.com/CTM-Labs/panya-charge-oss/releases")
    ):
        raise ValueError(f"releaseUrl outside allowlist: {url!r}")


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--config", type=Path, default=DEFAULT_CONFIG)
    parser.add_argument("--changelog", type=Path, default=DEFAULT_CHANGELOG)
    parser.add_argument("--out", type=Path, default=DEFAULT_OUT)
    parser.add_argument(
        "--check",
        action="store_true",
        help="Build and validate JSON, print to stdout, do not write --out",
    )
    parser.add_argument(
        "--github-release",
        action="store_true",
        help="Try enriching from the GitHub Releases API (falls back to CHANGELOG.md)",
    )
    args = parser.parse_args(argv)

    fetch = args.github_release or os.environ.get("GENERATE_SITE_RELEASE_FETCH") == "1"
    token = os.environ.get("GITHUB_TOKEN") or os.environ.get("GH_TOKEN")

    data = build_release(
        config_path=args.config,
        changelog_path=args.changelog,
        fetch_github=fetch,
        token=token,
    )
    validate_payload(data)

    if args.check:
        json.dump(data, sys.stdout, indent=2, ensure_ascii=False)
        sys.stdout.write("\n")
        return 0

    write_json(args.out, data)
    print(f"Wrote {args.out} ({data['versionDisplay']}, {len(data['highlights'])} highlights)")
    return 0


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except Exception as exc:  # noqa: BLE001 — CLI boundary
        print(f"error: {exc}", file=sys.stderr)
        raise SystemExit(1) from exc
