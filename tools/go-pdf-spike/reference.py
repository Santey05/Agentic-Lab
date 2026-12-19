"""Create a private pypdf layout reference; never commit the output."""

import json
import sys
from pathlib import Path

from pypdf import PdfReader


if len(sys.argv) != 3:
    raise SystemExit("usage: reference.py local.pdf private-reference.json")

reader = PdfReader(sys.argv[1])
pages = [page.extract_text(extraction_mode="layout") for page in reader.pages]
Path(sys.argv[2]).write_text(json.dumps(pages, ensure_ascii=False), encoding="utf-8")
