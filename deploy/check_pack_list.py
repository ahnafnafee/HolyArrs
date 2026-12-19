"""Fails when the signed language list has no pack for a version.

    python3 deploy/check_pack_list.py VERSION [--list URL_OR_FILE] [--langs app/backend/internal/plugins/languages.go]

The apps take the language packs for their own version from api.holyarrs.com/addons/languages/languages.json. A version with no
packs there leaves every user with a pack on English until they are published (issue 1125). The release workflow runs
this before it builds anything, so a tag without packs stops at once.
"""

import base64
import json
import pathlib
import re
import sys
import urllib.request

LIVE = "https://api.holyarrs.com/addons/languages/languages.json"


def listed(raw: bytes) -> dict[str, set[str]]:
    """Language code -> versions the signed list has a pack for (the signature is checked by the app, not here)."""
    payload = json.loads(base64.b64decode(json.loads(raw)["payload"]))
    out: dict[str, set[str]] = {}
    for e in payload.get("entries", []):
        if e.get("id", "").startswith("lang-"):
            out.setdefault(e["id"][5:], set()).add(e["version"])
    return out


def app_languages(source: pathlib.Path) -> list[str]:
    """The pack languages the app offers: LanguageCodes in the server's source."""
    found = re.search(r"var LanguageCodes = \[\]string\{(.*?)\}", source.read_text(encoding="utf-8"), re.S)
    codes = re.findall(r'"([a-z0-9-]+)"', found.group(1)) if found else []
    if not codes:
        raise SystemExit(f"no LanguageCodes in {source}")
    return codes


def missing(raw: bytes, version: str, langs: list[str]) -> list[str]:
    have = listed(raw)
    return [c for c in langs if version not in have.get(c, set())]


def main(argv: list[str]) -> int:
    args = [a for a in argv if not a.startswith("--")]
    opt = lambda n, d: argv[argv.index(n) + 1] if n in argv else d
    if not args:
        print(__doc__)
        return 2
    version = args[0]
    langs = app_languages(pathlib.Path(opt("--langs", "app/backend/internal/plugins/languages.go")))
    src = opt("--list", LIVE)
    raw = urllib.request.urlopen(urllib.request.Request(src, headers={"User-Agent": "holyarrs-release-check"}), timeout=30).read() if src.startswith("http") else pathlib.Path(src).read_bytes()
    gone = missing(raw, version, langs)
    if gone:
        print(f"::error::No language packs for {version} in the signed list ({len(gone)} of {len(langs)} missing: {', '.join(gone[:8])}...). Publish them first (HolyArrs-Languages, the Publish workflow), or every pack user sees English.")
        return 1
    print(f"language packs: all {len(langs)} languages listed for {version}")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
