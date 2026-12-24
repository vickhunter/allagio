#!/usr/bin/env python3
"""Check relative links in docs that moved under docs/internal.

Scans every markdown file under docs/internal, and every other markdown
file that links at those moved docs. A link must be http(s), mailto, a
fragment, or a path that exists relative to the file. Root-shaped paths
such as docs/HOSTING.md are resolved from the file, which is what broke
when STATUS.md left the repository root.
"""

import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
LINK = re.compile(r"!\[[^\]]*\]\(([^)\s]+)\)|\[[^\]]*\]\(([^)\s]+)\)")
MOVED = (
    "docs/internal/",
    "STATUS.md",
    "MVP_CHECKLIST.md",
    "DISTRIBUTOOR_PLAN.md",
    "Distributoor-conversation.md",
)


def markdown_files(path):
    return [p for p in path.rglob("*.md") if p.is_file() and ".git" not in p.parts]


def links_to_moved(text):
    for match in LINK.finditer(text):
        target = match.group(1) or match.group(2)
        if any(name in target for name in MOVED):
            return True
    return False


def files_to_scan():
    chosen = markdown_files(ROOT / "docs" / "internal")
    seen = {p.resolve() for p in chosen}
    for path in markdown_files(ROOT):
        if path.resolve() in seen or "node_modules" in path.parts:
            continue
        text = path.read_text(errors="ignore")
        if links_to_moved(text):
            chosen.append(path)
            seen.add(path.resolve())
    return chosen


def is_remote(target):
    return target.startswith(("http://", "https://", "mailto:"))


def resolve_target(source, target):
    path = target.split("#", 1)[0]
    if not path:
        return None
    if path.startswith("/"):
        return ROOT / path.lstrip("/")
    return (source.parent / path).resolve()


def main():
    broken = []
    checked = 0
    scanned = files_to_scan()
    for path in scanned:
        text = path.read_text(errors="ignore")
        for match in LINK.finditer(text):
            target = match.group(1) or match.group(2)
            if is_remote(target) or target.startswith("#"):
                continue
            checked += 1
            resolved = resolve_target(path, target)
            if resolved is None or resolved.exists():
                continue
            line = text[: match.start()].count("\n") + 1
            broken.append(f"{path.relative_to(ROOT)}:{line} {target}")
    print(f"scanned {len(scanned)} files")
    print(f"checked {checked} relative links")
    print(f"broken {len(broken)}")
    for item in broken:
        print(item)
    return 1 if broken else 0


if __name__ == "__main__":
    sys.exit(main())
