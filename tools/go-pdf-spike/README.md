# KAN-10: Go PDF extraction experiment

Jira: https://santey05.atlassian.net/browse/KAN-10

This is a feasibility experiment for KAN-9, not a production parser or backend.
The extractor emits page numbers, rows, text and coordinates as JSON. Its output
contains bank data and must stay in ignored `work/`. Do not enable library debug logs.

## Local reproduction

Run commands from the repository root. Install Go separately or use a toolchain
under ignored `work/`. The experiment was run with Go 1.27.5 on Windows/amd64.
The Go dependency version and checksums are pinned in go.mod and go.sum.

PowerShell, with Go available as `go`:

```powershell
$projectRoot = (Get-Location).Path
$env:GOENV = 'off'
$env:GOTOOLCHAIN = 'local'
$env:GOTELEMETRY = 'off'
$env:GOPATH = Join-Path $projectRoot 'work/go-path'
$env:GOCACHE = Join-Path $projectRoot 'work/go-cache'
$env:GOTMPDIR = Join-Path $projectRoot 'work/go-tmp'
New-Item -ItemType Directory -Force work/go-pdf-spike,$env:GOTMPDIR | Out-Null
go -C tools/go-pdf-spike build -o "$projectRoot/work/go-pdf-spike/extract.exe" .
go -C tools/go-pdf-spike vet ./...
# Replace the input path with the local sample; do not copy it into this directory.
& ./work/go-pdf-spike/extract.exe 'samples/input.pdf' > work/go-pdf-spike/go.json
```

For independent comparison, install `requirements-reference.txt` into a Python
environment inside the project. Then run with that Python:

```powershell
python tools/go-pdf-spike/reference.py 'samples/input.pdf' work/go-pdf-spike/reference.json
python tools/go-pdf-spike/compare.py work/go-pdf-spike/go.json work/go-pdf-spike/reference.json
```

Reference extraction uses pypdf layout mode. The comparison checks per-page
non-whitespace character counts, ordered date pairs and three RUB amount columns,
direction signs, statement income/expense totals and the balance equation.
Amounts are compared as integer kopecks; private monetary values are not printed.
The comparison assumes this particular VTB text layout and must not be used as a
general parser. A passing exit status means only the listed extraction checks passed.

## Result

On the one authorized local text PDF:

- All 73 pages were extracted and matched pypdf's non-whitespace character counts.
- All 1,114 operation date/amount rows matched pypdf in order on every page,
  including the first and last operations of each page.
- No Unicode replacement characters were found. Cyrillic text was retained.
- Zero values, kopecks and income/expense directions passed comparison.
- Income/expense totals and the opening/closing balance equation matched the PDF.
- Multiline text and coordinates are available, but correct attachment of every
  description and counterparty to an operation has **not** been verified.
- The first page was visually inspected. No claim of full visual review is made.
- The tool builds, `go vet` passes, and an invalid PDF and missing arguments are
  rejected with nonzero exit codes.

These results support trying Go + SQLite for the backend. They do not settle the
architecture decision, certify all VTB PDF formats, or prove a production parser.
OCR, scanned PDFs, encryption, malformed-input hardening and multi-bank support
were not tested. Production upload handling still needs size/time limits and
isolated parsing. The actual PDF and extracted files are not included.

The next parser task should reconstruct transaction boundaries and verify
multiline descriptions and counterparties, using synthetic public fixtures and
local-only checks against the authorized sample.

## Sources and license

- [ledongthuc/pdf](https://github.com/ledongthuc/pdf), BSD-3-Clause, supports text,
  coordinates and row/column extraction. Preserve its license when redistributing.
- [pypdf](https://pypdf.readthedocs.io/en/stable/user/extract-text.html), used only
  as an independent local comparison tool; it is not a proposed backend dependency.
