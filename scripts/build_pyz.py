"""Build dist/factory.pyz, byte for byte reproducible.

Run: python3 -I scripts/build_pyz.py [--out dist/factory.pyz]

Same source tree, same bytes, same sha256: fixed timestamps, sorted
entries, fixed permissions. Design 12.12: every job checks the file by hash.
"""

import argparse
import hashlib
import sys
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
PACKAGE = ROOT / "factory"
FIXED_TIME = (1980, 1, 1, 0, 0, 0)
MAIN = b"import sys\nfrom factory.cli import main\nsys.exit(main())\n"
SHEBANG = b"#!/usr/bin/env python3\n"


def files() -> list[Path]:
    out = []
    for path in sorted(PACKAGE.rglob("*")):
        if path.is_dir() or "__pycache__" in path.parts or path.suffix == ".pyc":
            continue
        if path.is_symlink():
            raise SystemExit(f"refusing symlink {path}")
        out.append(path)
    return out


def _entry(name: str) -> zipfile.ZipInfo:
    info = zipfile.ZipInfo(name, FIXED_TIME)
    info.compress_type = zipfile.ZIP_DEFLATED
    info.external_attr = 0o644 << 16
    info.create_system = 3
    return info


def build(out: Path) -> str:
    out.parent.mkdir(parents=True, exist_ok=True)
    tmp = out.with_suffix(".tmp")
    with open(tmp, "wb") as fh:
        fh.write(SHEBANG)
        with zipfile.ZipFile(fh, "w") as zf:
            zf.writestr(_entry("__main__.py"), MAIN)
            for path in files():
                rel = path.relative_to(ROOT).as_posix()
                zf.writestr(_entry(rel), path.read_bytes())
    tmp.replace(out)
    return hashlib.sha256(out.read_bytes()).hexdigest()


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--out", default=str(ROOT / "dist" / "factory.pyz"))
    args = ap.parse_args()
    digest = build(Path(args.out))
    print(f"{digest}  {args.out}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
