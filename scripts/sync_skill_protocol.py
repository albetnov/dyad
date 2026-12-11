#!/usr/bin/env python3
"""Copy or check canonical protocol references distributed with the Dyad skill.

Run from any directory:

    python scripts/sync_skill_protocol.py
    python scripts/sync_skill_protocol.py --check
"""

from __future__ import annotations

import argparse
import sys
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parent.parent
CANONICAL = REPO_ROOT / "docs" / "protocol" / "v1.md"
SKILL_COPY = REPO_ROOT / "skills" / "dyad" / "references" / "protocol" / "v1.md"


def main() -> int:
    parser = argparse.ArgumentParser(
        description="Synchronize the Dyad skill's generated protocol reference."
    )
    parser.add_argument(
        "--check",
        action="store_true",
        help="fail if the generated skill reference is missing or stale",
    )
    args = parser.parse_args()

    try:
        canonical = CANONICAL.read_bytes()
    except OSError as exc:
        print(f"error: cannot read canonical protocol {CANONICAL}: {exc}", file=sys.stderr)
        return 1

    if args.check:
        try:
            distributed = SKILL_COPY.read_bytes()
        except OSError as exc:
            print(f"error: generated protocol reference is missing or unreadable: {exc}", file=sys.stderr)
            return 1
        if distributed != canonical:
            print(
                "error: generated skill protocol reference is stale; "
                "run python scripts/sync_skill_protocol.py",
                file=sys.stderr,
            )
            return 1
        print("skill protocol reference matches docs/protocol/v1.md")
        return 0

    try:
        SKILL_COPY.parent.mkdir(parents=True, exist_ok=True)
        SKILL_COPY.write_bytes(canonical)
    except OSError as exc:
        print(f"error: cannot write generated skill protocol reference: {exc}", file=sys.stderr)
        return 1
    print(f"generated {SKILL_COPY.relative_to(REPO_ROOT)} from {CANONICAL.relative_to(REPO_ROOT)}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
