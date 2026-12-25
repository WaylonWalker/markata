#!/usr/bin/env python3
"""Add the Python API to go-to-wheel output, rebuilding wheel RECORD hashes."""
import base64
import csv
import hashlib
import io
import sys
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent

# Third-party notices shipped in each wheel's dist-info/licenses directory.
# Apache-2.0 section 4(d) requires gomathgo's NOTICE with binary distributions.
LICENSE_FILES = {
    "lucide.txt": ROOT / "pkg/plugins/standalone_icons/LICENSE",
    "gomathgo/LICENSE": ROOT / "third_party/gomathgo/LICENSE",
    "gomathgo/NOTICE": ROOT / "third_party/gomathgo/NOTICE",
    "perfect-freehand/LICENSE": ROOT / "third_party/perfect-freehand/LICENSE",
    "perfect-freehand/NOTICE": ROOT / "third_party/perfect-freehand/NOTICE",
    "roughjs/LICENSE": ROOT / "third_party/roughjs/LICENSE",
    "roughjs/NOTICE": ROOT / "third_party/roughjs/NOTICE",
}


def add_renderer(wheel: Path) -> None:
    source = Path(__file__).resolve().parent.parent / "python/markata/rendering.py"
    pool_source = source.with_name("pool.py")
    with zipfile.ZipFile(wheel) as archive:
        members = [(item, archive.read(item)) for item in archive.infolist()]
    licenses = {name: path.read_bytes() for name, path in LICENSE_FILES.items()}
    records = []
    temporary = wheel.with_suffix(".tmp")
    try:
        with zipfile.ZipFile(temporary, "w", compression=zipfile.ZIP_DEFLATED) as archive:
            for item, content in members:
                if item.filename.endswith(".dist-info/RECORD"):
                    record_path = item.filename
                    continue
                if item.filename in {"markata/rendering.py", "markata/pool.py"} or any(
                    item.filename.endswith(".dist-info/licenses/" + name) for name in licenses
                ):
                    continue
                if item.filename == "markata/__init__.py":
                    imports = b"from .rendering import Appearance, appearance, assets, RenderError, RenderResult, render, render_async, workspace_files"
                    if imports not in content:
                        content += b"\n" + imports + b"\n"
                    if b"from .pool import RendererPool" not in content:
                        content += b"from .pool import RendererPool\n"
                archive.writestr(item, content)
                records.append(record(item.filename, content))
            content = source.read_bytes()
            archive.writestr("markata/rendering.py", content)
            records.append(record("markata/rendering.py", content))
            pool_content = pool_source.read_bytes()
            archive.writestr("markata/pool.py", pool_content)
            records.append(record("markata/pool.py", pool_content))
            for name, license_content in licenses.items():
                license_path = record_path.rsplit("/", 1)[0] + "/licenses/" + name
                archive.writestr(license_path, license_content)
                records.append(record(license_path, license_content))
            buffer = io.StringIO(newline="")
            writer = csv.writer(buffer)
            writer.writerows(records)
            writer.writerow((record_path, "", ""))
            archive.writestr(record_path, buffer.getvalue())
        temporary.replace(wheel)
    finally:
        temporary.unlink(missing_ok=True)


def record(name: str, content: bytes) -> tuple[str, str, str]:
    digest = base64.urlsafe_b64encode(hashlib.sha256(content).digest()).rstrip(b"=").decode()
    return name, "sha256=" + digest, str(len(content))


if __name__ == "__main__":
    wheels = sorted(Path(sys.argv[1]).glob("*.whl"))
    if not wheels:
        raise SystemExit("No wheels found")
    for wheel in wheels:
        add_renderer(wheel)
