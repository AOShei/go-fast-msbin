#!/usr/bin/env python3
"""Workbooks of known content, and the documents this library must make of
them.

    python3 -I testdata/gen/fixtures.py

Each workbook below is described once, as data: its sheets, what is in
each cell, how the cell's number format shows it, what is hidden, merged or
in the page headers and footers, and the tables its cells make. From that
description this script writes:

  testdata/corpus/fixtures/<name>.xls   the workbook, written by xlwt
  testdata/corpus/fixtures/<name>.xlsx  for a workbook with a twin, the same
                                        content written by openpyxl
  testdata/gen/expected/<name>.json     the document go-fast-msbin must make
                                        of <name>.xls with default options
  testdata/gen/expected/<name>.cells.json  the same with Options.Cells
  testdata/gen/manifest.json            the size and SHA-256 of each file

The expected documents are written from the description, never from what
the library makes of the files, so a difference is a defect of the library
(or of the description). The workbooks are not committed (they are test
files: testdata/corpus/ is ignored); the expected documents and the
manifest are, and this script makes the same bytes on every run, so CI
runs it and checks that nothing committed changes. TestGeneratedFixtures
compares the library's output with the expected documents;
TestGeneratedTwins compares what this library reads of each .xls with
what go-fast-ooxml's command reads of its .xlsx twin, cell by cell.

What a cell shows follows Excel's display of the value through its
number format (numbers rounded on fifteen significant digits, as Excel
rounds them), with go-fast-core's two documented exceptions (README,
numfmt): dates and times in ISO 8601, and padding written as one space,
with the space at the ends removed. Text is given without the white space
at its ends, as go-fast-ooxml gives a .xlsx cell's text. Tables follow
go-fast-core's rule for a sheet: each region of filled cells with empty
rows and columns around it is a table (internal/grid). Page headers and footers follow go-fast-core's headercode.

Requires xlwt 1.3.0 and openpyxl 3.1.5 (testdata/gen/requirements.txt;
bench-env/.venv-ooxml has both).
"""
import datetime
import hashlib
import io
import json
import os
import re
import sys
import zipfile

# openpyxl writes XML with lxml where lxml is installed, and with the
# standard library's ElementTree otherwise, and the two write different
# bytes: the standard library's always, so that the files are the same on
# every machine.
os.environ["OPENPYXL_LXML"] = "False"

import openpyxl  # noqa: E402
import xlwt  # noqa: E402
from openpyxl.utils.datetime import CALENDAR_MAC_1904  # noqa: E402

HERE = os.path.dirname(os.path.abspath(__file__))
TESTDATA = os.path.dirname(HERE)
OUT = os.path.join(TESTDATA, "corpus", "fixtures")
EXPECTED = os.path.join(HERE, "expected")

# go-fast-core's schema version, which every document states.
SCHEMA = "0.4"
XLS_MIME = "application/vnd.ms-excel"

# In the 1900 date system day 1 is 1900-01-01, and day 60 is
# 1900-02-29, a day that never was: Excel counts 1900 as a leap year. So
# a date before 1900-03-01 is its days since 1899-12-31, and a date from
# then on its days since 1899-12-30. In the 1904 date system day 0 is
# 1904-01-01.
EPOCH_1900 = datetime.date(1899, 12, 30)
MARCH_1900 = datetime.date(1900, 3, 1)
EPOCH_1904 = datetime.date(1904, 1, 1)


def serial(d, t=None, date1904=False):
    """The serial number a workbook stores for a date (and a time of day)."""
    days = 0
    if d and date1904:
        days = (d - EPOCH_1904).days
    elif d:
        days = (d - EPOCH_1900).days - (1 if d < MARCH_1900 else 0)
    secs = (t.hour * 3600 + t.minute * 60 + t.second) if t else 0
    return days + secs / 86400


class Cell:
    """What a cell holds, its number format, and what it shows.

    kind is "text", "number", "date", "bool" or "error"; shown is the text
    the document gives for it, value (Options.Cells) the stored value where
    shown does not give it in full: the least digits that read back as the
    same float64, written as ECMAScript's Number::toString writes a number
    (and encoding/json a float64): in decimal from 1e-6 up to 1e21, and
    with an exponent ("1e+21", "1e-7") outside."""

    def __init__(self, v, shown=None, fmt=None, kind=None, value=None):
        self.v, self.fmt, self.kind = v, fmt, kind
        if kind is None:
            if isinstance(v, bool):
                self.kind = "bool"
            elif isinstance(v, (int, float)):
                self.kind = "number"
            else:
                self.kind = "text"
        if shown is None:
            shown = {True: "TRUE", False: "FALSE"}.get(v, v) if self.kind == "bool" else v
        self.shown, self.value = shown, value


def T(s, shown=None):
    return Cell(s, shown)


def N(v, shown, fmt=None, value=None):
    return Cell(v, shown, fmt, value=value)


def D(v, shown, fmt, value=None):
    return Cell(v, shown, fmt, kind="date", value=value)


def E(code):
    return Cell(code, kind="error")


class Sheet:
    def __init__(self, name, cells=(), tables=(), header=None, footer=None, hidden_rows=(), hidden_cols=(),
                 merges=(), visibility=0):
        self.name = name
        self.cells = dict(cells)  # (row, col) from 0: Cell
        self.tables = tables  # the expected tables: (first row, first column, last row, last column)
        self.header, self.footer = header, footer  # (code, text)
        self.hidden_rows, self.hidden_cols = set(hidden_rows), set(hidden_cols)
        self.merges = merges  # (first row, first column, last row, last column)
        self.visibility = visibility  # 0 shown, 1 hidden, 2 very hidden


class Book:
    def __init__(self, name, sheets, twin=True, date1904=False, formulas=()):
        self.name, self.sheets, self.twin, self.date1904 = name, sheets, twin, date1904
        # Formulas xlwt writes with no result to show (its FORMULA record
        # says the result is the empty string): (sheet, row, col, text).
        self.formulas = formulas


def rows(top, left, data):
    """Cells from a list of rows, starting at (top, left); None leaves a
    cell empty."""
    out = {}
    for r, row in enumerate(data):
        for c, cell in enumerate(row):
            if cell is not None:
                out[(top + r, left + c)] = cell if isinstance(cell, Cell) else T(cell)
    return out


def merged(*parts):
    out = {}
    for p in parts:
        out.update(p)
    return out


# ------------------------------------------------------------------ content

MONEY = "#,##0.00"
ACCOUNTING = "#,##0.00;(#,##0.00)"
EURO = '#,##0.00 "€"'
NBSP = "\u00a0"

ventes = Sheet(
    "Ventes",
    cells=merged(
        # A table with a merged heading over two columns, a hidden row and
        # a hidden column (D).
        rows(0, 0, [
            ["Région", "Ventes 2024", None, "Remarque"],
            ["Nom", "T1", "T2", "Commentaire"],
            ["Île-de-France", N(1234.5, "1,234.50", MONEY, value="1234.5"), N(0.125, "12.5%", "0.0%", value="0.125"),
             "naïve façade"],
            ["Provence-Alpes-Côte d’Azur", N(-1234.5, "(1,234.50)", ACCOUNTING, value="-1234.5"),
             N(0.25, "25%", "0%", value="0.25"), "«" + NBSP + "citée" + NBSP + "»"],
            ["Bretagne", N(42, "42"), N(7, "7"), "Ligne 1\nLigne 2"],
            ["Total", N(1234567, "1,234,567", "#,##0", value="1234567"),
             N(12345, "1.23E+04", "0.00E+00", value="12345"), N(1234.5, "1,234.50 €", EURO, value="1234.5")],
        ]),
        # Below an empty row: dates, times, truth values and errors.
        rows(7, 0, [
            ["Date", "Heure", "Vrai ou faux", "Erreur"],
            [D(serial(datetime.date(2024, 3, 1)), "2024-03-01", "dd/mm/yyyy", value="45352"),
             D(serial(None, datetime.time(14, 30)), "14:30:00", "hh:mm:ss", value="0.6041666666666666"),
             Cell(True), E("#NULL!")],
            [D(serial(datetime.date(2024, 3, 1), datetime.time(18, 0)), "2024-03-01T18:00:00", "dd/mm/yyyy hh:mm",
               value="45352.75"),
             N(1.5, "1 1/2", "# ?/?", value="1.5"), Cell(False), E("#DIV/0!")],
            [D(serial(datetime.date(1900, 2, 28)), "1900-02-28", "yyyy-mm-dd", value="59"),
             N(0.75, "3/4", "# ?/?", value="0.75"), None, E("#VALUE!")],
            [D(serial(datetime.date(1999, 12, 31)), "1999-12-31", "d mmmm yyyy", value="36525"),
             None, None, E("#REF!")],
            [None, None, None, E("#NAME?")],
            [None, None, None, E("#NUM!")],
            [None, None, None, E("#N/A")],
        ]),
        # Beside it, past an empty column: codes kept as text.
        rows(7, 5, [
            ["Code", "Libellé"],
            ["00123", "Œuvre"],
            [N(42, "42", "@"), "Cœur"],
        ]),
        # Alone, past an empty row.
        rows(16, 0, [["Fin du rapport"]]),
    ),
    tables=[(0, 0, 5, 3), (7, 0, 14, 3), (7, 5, 9, 6), (16, 0, 16, 0)],
    merges=[(0, 1, 0, 2)],
    hidden_rows=[4],
    hidden_cols=[3],
    header=('&L&"Arial,Gras"&14Rapport &B&&&B annexes&CVentes&RPage &P sur &N',
            "Rapport & annexes\tVentes\tPage &[Page] sur &[Pages]"),
    footer=("&C&F — &A", "&[File] — &[Tab]"),
)

ecritures = Sheet(
    "Écritures",
    cells=rows(0, 0, [
        ["Langue", "Texte"],
        ["français", "L’été à Paris : « déjà vu »"],
        ["English", "The quick brown fox"],
        ["日本語", "東京"],
        ["Ελληνικά", "Αθήνα"],
        ["emoji", "😀 sourire"],
        ["espaces", T("  au bord  ")],
    ]),
    tables=[(0, 0, 6, 1)],
    header=("", None),
    footer=("", None),
)

masquee = Sheet(
    "Masquée",
    cells=rows(0, 0, [["Clé", "Valeur"], ["a", N(1, "1")]]),
    tables=[(0, 0, 1, 1)],
    header=("", None), footer=("&CPied", "Pied"),
    visibility=1,
)

tres_masquee = Sheet(
    "Très masquée",
    cells=rows(2, 1, [["secret"]]),
    tables=[(2, 1, 2, 1)],
    header=("", None), footer=("", None),
    visibility=2,
)

vide = Sheet("Vide", header=("", None), footer=("", None))

dates = Sheet(
    "Dates",
    cells=rows(0, 0, [
        ["Quoi", "Valeur"],
        ["Jour 0", D(0, "1904-01-01", "yyyy-mm-dd", value="0")],
        ["Un jour", D(serial(datetime.date(2024, 3, 1), date1904=True), "2024-03-01", "dd/mm/yyyy", value="43890")],
        ["Un moment", D(serial(datetime.date(2024, 3, 1), datetime.time(9, 5, 30), date1904=True),
                        "2024-03-01T09:05:30", "yyyy-mm-dd hh:mm:ss", value="43890.37881944444")],
        ["Un nombre", N(43890, "43890")],
    ]),
    tables=[(0, 0, 4, 1)],
    header=("", None), footer=("", None),
)

nombres = Sheet(
    "Nombres",
    cells=rows(0, 0, [
        ["Quoi", "Valeur"],
        ["un tiers", N(1 / 3, "0.333333333333333", value="0.3333333333333333")],
        ["0,1 + 0,2", N(0.1 + 0.2, "0.3", value="0.30000000000000004")],
        ["grand", N(1e20, "1E+20", value="100000000000000000000")],
        ["dix-huit chiffres", N(123456789012345678, "1.23456789012346E+17", value="123456789012345680")],
        ["sept chiffres", N(1234567, "1234567")],
        ["onze chiffres", N(12345678901, "12345678901")],
        ["petit", N(0.000012345, "0.000012345")],
        ["arrondi", N(2.005, "2.01", "0.00", value="2.005")],
        ["zéro", N(0, "zéro", '0;-0;"zéro"', value="0")],
        ["moins", N(-7, "-7")],
        ["formule", None],
    ]),
    tables=[(0, 0, 11, 1)],
    header=("", None), footer=("", None),
)

BOOKS = [
    Book("classeur", [ventes, ecritures, masquee, tres_masquee, vide]),
    Book("dates1904", [dates], date1904=True),
    # Not twinned: openpyxl writes a float with sixteen significant digits,
    # so 0.1 + 0.2 and the eighteen-digit number would not be the same in
    # the .xlsx; and xlwt writes a formula with the empty string as its
    # result, which openpyxl cannot.
    Book("nombres", [nombres], twin=False, formulas=[("Nombres", 11, 1, "B6*2")]),
]


# ------------------------------------------------------------------ writers

# The codes of the error values ([MS-XLS] 2.5.11, BErr). xlwt's own table
# of names gives #VALUE! the code of #NUM! and has no "#N/A", so the codes
# are given.
BERR = {"#NULL!": 0x00, "#DIV/0!": 0x07, "#VALUE!": 0x0F, "#REF!": 0x17, "#NAME?": 0x1D, "#NUM!": 0x24, "#N/A": 0x2A}


def write_xls(book, path):
    wb = xlwt.Workbook(encoding="utf-8")
    wb.dates_1904 = book.date1904
    styles = {}

    def style(fmt):
        if fmt not in styles:
            styles[fmt] = xlwt.easyxf(num_format_str=fmt)
        return styles[fmt]

    for sh in book.sheets:
        ws = wb.add_sheet(sh.name)
        ws.visibility = sh.visibility
        # Under Python 3, xlwt 1.3.0's setters refuse a str and take bytes
        # as ASCII; the record writer takes a str as it is.
        ws._Worksheet__header_str = sh.header[0] if sh.header else ""
        ws._Worksheet__footer_str = sh.footer[0] if sh.footer else ""
        merged_rest = set()
        for r0, c0, r1, c1 in sh.merges:
            ws.merge(r0, r1, c0, c1)
            merged_rest |= {(r, c) for r in range(r0, r1 + 1) for c in range(c0, c1 + 1)} - {(r0, c0)}
        for (r, c), cell in sorted(sh.cells.items()):
            row = ws.row(r)
            if cell.kind == "error":
                row.set_cell_error(c, BERR[cell.v])
            elif cell.fmt:
                row.write(c, cell.v, style(cell.fmt))
            else:
                row.write(c, cell.v)
        for s, r, c, text in book.formulas:
            if s == sh.name:
                ws.write(r, c, xlwt.Formula(text))
        for r in sh.hidden_rows:
            ws.row(r).hidden = True
        for c in sh.hidden_cols:
            ws.col(c).hidden = True
    buf = io.BytesIO()
    wb.save(buf)
    return buf.getvalue()


def write_xlsx(book, path):
    wb = openpyxl.Workbook()
    if book.date1904:
        wb.epoch = CALENDAR_MAC_1904
    wb.remove(wb.active)
    # Fixed properties, so that the same content gives the same bytes.
    fixed = datetime.datetime(2026, 1, 1)
    wb.properties.creator = "go-fast-msbin fixtures"
    wb.properties.created = fixed
    wb.properties.modified = fixed
    for sh in book.sheets:
        ws = wb.create_sheet(sh.name)
        ws.sheet_state = ("visible", "hidden", "veryHidden")[sh.visibility]
        for code, target in ((sh.header, ws.oddHeader), (sh.footer, ws.oddFooter)):
            if code and code[0]:
                part = {"&L": target.left, "&C": target.center, "&R": target.right}
                # Split the code into its sections, as openpyxl writes each
                # with its own "&L", "&C" or "&R".
                text, cur, i = code[0], None, 0
                chunks = {}
                while i < len(text):
                    if text[i:i + 2] in part:
                        cur = text[i:i + 2]
                        chunks[cur] = ""
                        i += 2
                        continue
                    chunks[cur] = chunks.get(cur, "") + text[i]
                    i += 1
                for key, val in chunks.items():
                    part[key].text = val
        for (r, c), cell in sorted(sh.cells.items()):
            x = ws.cell(r + 1, c + 1, cell.v)
            if cell.kind == "error":
                x.data_type = "e"
            if cell.fmt:
                x.number_format = cell.fmt
        for r0, c0, r1, c1 in sh.merges:
            ws.merge_cells(start_row=r0 + 1, start_column=c0 + 1, end_row=r1 + 1, end_column=c1 + 1)
        for r in sh.hidden_rows:
            ws.row_dimensions[r + 1].hidden = True
        for c in sh.hidden_cols:
            ws.column_dimensions[openpyxl.utils.get_column_letter(c + 1)].hidden = True
    buf = io.BytesIO()
    wb.save(buf)
    # openpyxl dates each member of the archive with the time it writes
    # it, and sets the workbook's modified date to that time: store the
    # members again, in the same order, uncompressed and dated 1980-01-01,
    # with the modified date of the properties set above, so that the
    # bytes do not change from run to run.
    out = io.BytesIO()
    with zipfile.ZipFile(buf) as src, zipfile.ZipFile(out, "w", zipfile.ZIP_STORED) as dst:
        for info in src.infolist():
            data = src.read(info.filename)
            if info.filename == "docProps/core.xml":
                data = re.sub(rb"(<dcterms:modified[^>]*>)[^<]*", rb"\g<1>2026-01-01T00:00:00Z", data)
            # On Windows, openpyxl writes a sheet with et_xmlfile (a copy of
            # ElementTree's writer) into a file opened as text with no
            # newline argument, which turns a line feed in a cell into CR
            # LF. An XML reader takes CR LF as a line feed (XML 1.0,
            # 2.11), so the content is the same either way: write the line
            # feed.
            data = data.replace(b"\r\n", b"\n")
            member = zipfile.ZipInfo(info.filename, (1980, 1, 1, 0, 0, 0))
            member.create_system = 3  # as on Unix; zipfile says 0 on Windows
            dst.writestr(member, data)
    return out.getvalue()


# ------------------------------------------------------------------ expected

def a1(r, c):
    letters = ""
    c += 1
    while c:
        c, rem = divmod(c - 1, 26)
        letters = chr(65 + rem) + letters
    return f"{letters}{r + 1}"


def expected_table(sh, rect, cells_opt, hidden_sheet, formulas=()):
    r0, c0, r1, c1 = rect
    grid = [["" for _ in range(c1 - c0 + 1)] for _ in range(r1 - r0 + 1)]
    details = []
    for (r, c), cell in sorted(sh.cells.items()):
        if r0 <= r <= r1 and c0 <= c <= c1 and cell.shown:
            grid[r - r0][c - c0] = cell.shown
            if cells_opt and cell.kind != "text":
                d = {"row": r - r0, "col": c - c0, "type": cell.kind}
                if cell.value is not None:
                    d["value"] = cell.value
                details.append(d)
    if cells_opt:
        # A formula whose result is the empty string shows nothing, and
        # keeps its formula and type: text.
        for s, r, c, text in formulas:
            if s == sh.name and r0 <= r <= r1 and c0 <= c <= c1:
                details.append({"row": r - r0, "col": c - c0, "formula": text, "type": "text"})
        details.sort(key=lambda d: (d["row"], d["col"]))
    table = {"rows": grid}
    merges = [{"row": m[0] - r0, "col": m[1] - c0, "row_span": m[2] - m[0] + 1, "col_span": m[3] - m[1] + 1}
              for m in sh.merges if r0 <= m[0] <= r1 and c0 <= m[1] <= c1]
    if merges:
        table["merges"] = merges
    block = {"kind": "table", "origin": "inferred", "table": table, "loc": {"range": f"{a1(r0, c0)}:{a1(r1, c1)}"}}
    display = []
    if not hidden_sheet:
        # A hidden row or column of a shown sheet: the cells of the table
        # in it, rows first.
        for r in sorted(sh.hidden_rows):
            if r0 <= r <= r1:
                display.append({"row": r - r0, "col": 0, "row_span": 1, "col_span": c1 - c0 + 1, "display": "hidden"})
        for c in sorted(sh.hidden_cols):
            if c0 <= c <= c1:
                display.append({"row": 0, "col": c - c0, "row_span": r1 - r0 + 1, "col_span": 1, "display": "hidden"})
    if display:
        table["display"] = display
    if display or hidden_sheet:
        block["display"] = "hidden"
    if details:
        table["cells"] = details
    return block


def check(book):
    """The description agrees with itself: every cell that shows something
    is in exactly one of its sheet's tables, and the tables do not
    overlap."""
    for sh in book.sheets:
        for (r, c), cell in sh.cells.items():
            n = sum(1 for (r0, c0, r1, c1) in sh.tables if r0 <= r <= r1 and c0 <= c <= c1)
            if cell.shown and n != 1:
                sys.exit(f"{book.name}/{sh.name}: cell {a1(r, c)} is in {n} tables")


def expected(book, filename, size, cells_opt):
    parts = []
    for i, sh in enumerate(book.sheets):
        hidden = sh.visibility != 0
        blocks = []
        if sh.header and sh.header[1]:
            blocks.append({"kind": "header", "text": sh.header[1]})
        for rect in sh.tables:
            blocks.append(expected_table(sh, rect, cells_opt, hidden, book.formulas))
        if sh.footer and sh.footer[1]:
            blocks.append({"kind": "footer", "text": sh.footer[1]})
        if hidden:
            for b in blocks:
                b["display"] = "hidden"
        part = {"kind": "sheet", "number": i + 1, "name": sh.name}
        if hidden:
            part["display"] = "hidden"
        part["blocks"] = blocks
        if not blocks:
            # go-fast-core: a part parsed that has no text and no images.
            part["warnings"] = [{"code": "part.no_text", "severity": "info"}]
        parts.append(part)
    return {"schema_version": SCHEMA,
            "source": {"format": "xls", "name": filename, "mime": XLS_MIME, "size": size},
            "parts": parts}


def dump(obj):
    # Letters as they are, but a no-break space escaped, so that it is
    # seen in the file.
    return json.dumps(obj, ensure_ascii=False, indent=2).replace("\u00a0", "\\u00a0") + "\n"


def main():
    os.makedirs(OUT, exist_ok=True)
    os.makedirs(EXPECTED, exist_ok=True)
    manifest = {"written_by": {"xlwt": xlwt.__VERSION__, "openpyxl": openpyxl.__version__}, "files": {}}
    for book in BOOKS:
        check(book)
        made = {book.name + ".xls": write_xls(book, None)}
        if book.twin:
            made[book.name + ".xlsx"] = write_xlsx(book, None)
        for name, data in made.items():
            with open(os.path.join(OUT, name), "wb") as f:
                f.write(data)
            manifest["files"][name] = {"size": len(data), "sha256": hashlib.sha256(data).hexdigest()}
        size = len(made[book.name + ".xls"])
        for suffix, cells_opt in ((".json", False), (".cells.json", True)):
            with open(os.path.join(EXPECTED, book.name + suffix), "w", encoding="utf-8", newline="\n") as f:
                f.write(dump(expected(book, book.name + ".xls", size, cells_opt)))
    with open(os.path.join(HERE, "manifest.json"), "w", encoding="utf-8", newline="\n") as f:
        f.write(dump(manifest))


if __name__ == "__main__":
    main()
