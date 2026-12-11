#!/usr/bin/env python3
"""Prepare the pinned official Draw.io editor for experimental Go builds."""
import argparse
import hashlib
import json
from pathlib import Path, PurePosixPath
import shutil
import tempfile
from urllib.request import urlopen
from zipfile import ZipFile

VERSION = "32.6.10"
SHA256 = "a57b06b3b6a876a351dacfe65d027d9509319cd030e9bacf6ae04a034d66a38f"
URL = f"https://github.com/jgraph/drawio/releases/download/v{VERSION}/draw.war"
ROOT = Path(__file__).resolve().parents[1]
DEST = ROOT / "pkg/workbench/web/drawio-local"
ALLOWED = {".html", ".js", ".css", ".json", ".xml", ".txt", ".svg", ".png",
           ".gif", ".jpg", ".jpeg", ".ico", ".webp", ".woff", ".woff2",
           ".ttf", ".otf", ".eot", ".map", ".md", ".pdf", ".cur"}

def prepare(archive, dest):
    if hashlib.sha256(archive.read_bytes()).hexdigest() != SHA256:
        raise SystemExit("Pinned Draw.io release checksum mismatch")
    with tempfile.TemporaryDirectory(dir=dest.parent) as directory:
        staged = Path(directory) / "editor"
        staged.mkdir()
        with ZipFile(archive) as zipped:
            for entry in zipped.infolist():
                name = PurePosixPath(entry.filename)
                if (entry.is_dir() or not name.parts or name.is_absolute()
                        or ".." in name.parts or "\\" in entry.filename
                        or name.parts[0] in {"WEB-INF", "META-INF"}):
                    continue
                if name.suffix.lower() not in ALLOWED and name.name not in {"LICENSE", "NOTICE"}:
                    continue
                target = staged.joinpath(*name.parts)
                target.parent.mkdir(parents=True, exist_ok=True)
                target.write_bytes(zipped.read(entry))
        for required in ("index.html", "js/app.min.js"):
            if not (staged / required).is_file():
                raise SystemExit(f"Official release missing {required}")
        # Keep the generated distribution untracked until its size and
        # packaging strategy have been reviewed. Do not serve a partial copy.
        dest.mkdir(parents=True, exist_ok=True)
        for entry in dest.iterdir():
            if entry.name == ".gitignore":
                continue
            if entry.is_dir():
                shutil.rmtree(entry)
            else:
                entry.unlink()
        for entry in staged.iterdir():
            shutil.move(str(entry), dest / entry.name)
        (dest / "markata-ready.json").write_text(json.dumps({
            "version": VERSION, "sha256": SHA256, "experimental": True
        }) + "\n")

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--archive", type=Path)
    args = parser.parse_args()
    if args.archive:
        prepare(args.archive, DEST)
    else:
        with tempfile.TemporaryDirectory() as directory:
            archive = Path(directory) / "draw.war"
            with urlopen(URL, timeout=90) as response, archive.open("wb") as output:
                shutil.copyfileobj(response, output)
            prepare(archive, DEST)

if __name__ == "__main__":
    main()
