This is a local fork of `rsc.io/pdf` v0.1.1 (BSD-3-Clause, see LICENSE),
vendored here instead of imported as a module dependency.

Why: `rsc.io/pdf`'s stream decoder (`applyFilter` in read.go) only
implements the `FlateDecode` filter and panics with `"unknown filter " +
name` on anything else. Several real, well-formed PDFs use other standard
PDF filters instead — notably `ASCII85Decode`, used by ReportLab-generated
PDFs among others — which made Breno reject and report those files as
"corrupted or unsupported" even though they parse and extract cleanly with
e.g. poppler's `pdftotext`.

Added here: `ASCII85Decode`, `ASCIIHexDecode`, and `RunLengthDecode` support
in `applyFilter` (read.go), using the Go standard library
(`encoding/ascii85`, `encoding/hex`) plus a small hand-rolled
`runLengthDecode` for the PDF-spec run-length algorithm (7.4.5), since no
stdlib equivalent exists for that one.

Otherwise unmodified from upstream. If a future PDF-parsing bug turns up,
check `applyFilter`'s `default` panic first — it's the recurring source of
"unsupported filter" failures.

Also added for the scanned-PDF OCR fallback (`../pdf_ocr.go`):
`Value.RawReader()` (stream bytes after decryption, before filters) and
`DecodeFilter()` (one non-image filter, panics recovered into an error).
Image filters (DCTDecode, CCITTFaxDecode, Flate with PNG predictors) are
decoded in the extractor package, not here.

`Page.Content()` keeps space glyphs as Text runs (upstream dropped them):
for the standard 14 fonts (no /Widths) glyph positions can't recover word
boundaries, so the space glyph is the only one. `../pdf.go` joins runs by
position instead of writing a space after every run.
