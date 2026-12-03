"""Files for the sample workspaces, written with only Python's standard
library: pictures (PNG and lossless WebP, drawn on a small canvas), SVG,
PDF, Word (.docx), Excel (.xlsx) and PowerPoint (.pptx).

Office files are zips of XML, kept to what their readers need: Mila's own
viewers (docx-preview for Word, files/xlsxView.ts for Excel) and the office
suites. Every zip is written with fixed dates, so the same input makes the
same bytes.

JPEG, audio and video need an encoder Python lacks; sample-data.py's
--make-media draws their frames here and has ffmpeg encode them into
scripts/sample-media, where they are kept.
"""

from __future__ import annotations

import io
import math
import struct
import zipfile
import zlib
from xml.sax.saxutils import escape

RGB = tuple[int, int, int]


# Pictures.

class Canvas:
    """An RGB picture drawn at scale times its size and shrunk when written,
    which smooths the edges of shapes. Coordinates are in the final size."""

    def __init__(self, width: int, height: int, background: RGB = (255, 255, 255), scale: int = 2):
        self.width, self.height, self.s = width, height, scale
        self.w, self.h = width * scale, height * scale
        self.px = bytearray(bytes(background) * (self.w * self.h))

    def _span(self, y: int, x0: float, x1: float, c: RGB) -> None:
        a, b = max(int(round(x0)), 0), min(int(round(x1)), self.w)
        if 0 <= y < self.h and a < b:
            i = (y * self.w + a) * 3
            self.px[i:i + (b - a) * 3] = bytes(c) * (b - a)

    def rect(self, x: float, y: float, w: float, h: float, c: RGB) -> None:
        s = self.s
        for yy in range(max(int(y * s), 0), min(int((y + h) * s), self.h)):
            self._span(yy, x * s, (x + w) * s, c)

    def gradient(self, x: float, y: float, w: float, h: float, top: RGB, bottom: RGB) -> None:
        s = self.s
        y0, y1 = max(int(y * s), 0), min(int((y + h) * s), self.h)
        for yy in range(y0, y1):
            t = (yy - y0) / max(y1 - y0 - 1, 1)
            self._span(yy, x * s, (x + w) * s, tuple(round(a + (b - a) * t) for a, b in zip(top, bottom)))

    def polygon(self, points: list[tuple[float, float]], c: RGB) -> None:
        """A filled polygon, even-odd, sampled at pixel centers."""
        s = self.s
        pts = [(x * s, y * s) for x, y in points]
        ys = [p[1] for p in pts]
        for yy in range(max(int(min(ys)), 0), min(int(max(ys)) + 1, self.h)):
            yc = yy + 0.5
            xs = []
            for (xa, ya), (xb, yb) in zip(pts, pts[1:] + pts[:1]):
                if (ya <= yc < yb) or (yb <= yc < ya):
                    xs.append(xa + (yc - ya) * (xb - xa) / (yb - ya))
            xs.sort()
            for a, b in zip(xs[::2], xs[1::2]):
                self._span(yy, a, b, c)

    def ellipse(self, cx: float, cy: float, rx: float, ry: float, c: RGB) -> None:
        s = self.s
        cx, cy, rx, ry = cx * s, cy * s, rx * s, ry * s
        for yy in range(max(int(cy - ry), 0), min(int(cy + ry) + 1, self.h)):
            dy = (yy + 0.5 - cy) / ry
            if abs(dy) < 1:
                dx = rx * math.sqrt(1 - dy * dy)
                self._span(yy, cx - dx, cx + dx, c)

    def circle(self, cx: float, cy: float, r: float, c: RGB) -> None:
        self.ellipse(cx, cy, r, r, c)

    def ring(self, cx: float, cy: float, r: float, width: float, c: RGB) -> None:
        s = self.s
        cx, cy, ro, ri = cx * s, cy * s, r * s, (r - width) * s
        for yy in range(max(int(cy - ro), 0), min(int(cy + ro) + 1, self.h)):
            dy = yy + 0.5 - cy
            if abs(dy) >= ro:
                continue
            xo = math.sqrt(ro * ro - dy * dy)
            if abs(dy) < ri:
                xi = math.sqrt(ri * ri - dy * dy)
                self._span(yy, cx - xo, cx - xi, c)
                self._span(yy, cx + xi, cx + xo, c)
            else:
                self._span(yy, cx - xo, cx + xo, c)

    def line(self, x0: float, y0: float, x1: float, y1: float, width: float, c: RGB, round_ends: bool = True) -> None:
        d = math.hypot(x1 - x0, y1 - y0) or 1
        nx, ny = -(y1 - y0) / d * width / 2, (x1 - x0) / d * width / 2
        self.polygon([(x0 + nx, y0 + ny), (x1 + nx, y1 + ny), (x1 - nx, y1 - ny), (x0 - nx, y0 - ny)], c)
        if round_ends:
            self.circle(x0, y0, width / 2, c)
            self.circle(x1, y1, width / 2, c)

    def rgb(self) -> bytes:
        """The picture at its final size, as rows of RGB bytes."""
        if self.s == 1:
            return bytes(self.px)
        assert self.s == 2, "pictures are drawn at twice their size or at their size"
        stride = self.w * 3
        out = bytearray(self.width * self.height * 3)
        line = self.width * 3
        for y in range(self.height):
            a = self.px[2 * y * stride:(2 * y + 1) * stride]
            b = self.px[(2 * y + 1) * stride:(2 * y + 2) * stride]
            t = [p + q for p, q in zip(a, b)]
            row = bytearray(line)
            for ch in range(3):
                row[ch::3] = bytes((p + q) >> 2 for p, q in zip(t[ch::6], t[ch + 3::6]))
            out[y * line:(y + 1) * line] = row
        return bytes(out)

    def png(self) -> bytes:
        return png_of(self.width, self.height, self.rgb())

    def webp(self) -> bytes:
        return webp_of(self.width, self.height, self.rgb())


def png_of(width: int, height: int, rgb: bytes) -> bytes:
    stride = width * 3
    raw = b"".join(b"\x00" + rgb[y * stride:(y + 1) * stride] for y in range(height))

    def chunk(kind: bytes, data: bytes) -> bytes:
        return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", width, height, 8, 2, 0, 0, 0))
            + chunk(b"IDAT", zlib.compress(raw, 9)) + chunk(b"IEND", b""))


class _Bits:
    """Bits written least significant first, as WebP's lossless format reads them."""

    def __init__(self):
        self.out = bytearray()
        self.acc = 0
        self.n = 0

    def put(self, value: int, bits: int) -> None:
        self.acc |= value << self.n
        self.n += bits
        while self.n >= 8:
            self.out.append(self.acc & 255)
            self.acc >>= 8
            self.n -= 8

    def done(self) -> bytes:
        if self.n:
            self.out.append(self.acc & 255)
        return bytes(self.out)


_REVERSED = [int(f"{i:08b}"[::-1], 2) for i in range(256)]


def webp_of(width: int, height: int, rgb: bytes) -> bytes:
    """A lossless WebP (VP8L) with no transforms: each color an 8-bit code."""
    b = _Bits()
    b.put(0x2F, 8)
    b.put(width - 1, 14)
    b.put(height - 1, 14)
    b.put(0, 1)  # no alpha
    b.put(0, 3)  # version
    b.put(0, 1)  # no transform
    b.put(0, 1)  # no color cache
    b.put(0, 1)  # one set of prefix codes

    def every_byte(alphabet: int) -> None:
        # A normal code whose code lengths are told with a code of two
        # symbols, 0 and 8, one bit each: every byte value 8 bits long.
        b.put(0, 1)
        b.put(12 - 4, 4)  # code length codes in order up to symbol 8
        for length in (0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 1):  # 17 18 0 1 2 3 4 5 16 6 7 8
            b.put(length, 3)
        b.put(0, 1)  # every symbol's length follows
        for sym in range(alphabet):
            b.put(1 if sym < 256 else 0, 1)

    every_byte(256 + 24)  # green, with the length codes, all unused
    every_byte(256)  # red
    every_byte(256)  # blue
    b.put(1, 1); b.put(0, 1); b.put(1, 1); b.put(255, 8)  # alpha: always 255
    b.put(1, 1); b.put(0, 1); b.put(0, 1); b.put(0, 1)  # distance: never used
    for i in range(0, len(rgb), 3):
        r, g, bl = rgb[i], rgb[i + 1], rgb[i + 2]
        b.put(_REVERSED[g] | _REVERSED[r] << 8 | _REVERSED[bl] << 16, 24)
    data = b.done()
    pad = b"\x00" if len(data) % 2 else b""
    chunk = b"VP8L" + struct.pack("<I", len(data)) + data + pad
    return b"RIFF" + struct.pack("<I", 4 + len(chunk)) + b"WEBP" + chunk


# PDF.

def _pdf_text(s: str) -> str:
    s = s.replace("’", "'").replace("‘", "'").replace("“", '"').replace("”", '"')
    s = s.encode("latin-1", "replace").decode("latin-1")
    return s.replace("\\", "\\\\").replace("(", "\\(").replace(")", "\\)")


def _wrap(text: str, size: float, width: float) -> list[str]:
    """Lines of text no wider than width points, by Helvetica's average letter."""
    most = max(int(width / (size * 0.5)), 10)
    out, line = [], ""
    for word in text.split():
        if line and len(line) + 1 + len(word) > most:
            out.append(line)
            line = word
        else:
            line = f"{line} {word}" if line else word
    return out + ([line] if line else [])


class Pdf:
    """A PDF of letter pages, written top to bottom: headings, paragraphs,
    lists, tables and colored bars. Text is Helvetica."""

    W, H, M = 612, 792, 64

    def __init__(self, title: str, footer: str = ""):
        self.title, self.footer = title, footer
        self.pages: list[list[str]] = []
        self.new_page()

    def new_page(self) -> None:
        self.pages.append([])
        self.y = self.H - self.M

    def _need(self, h: float) -> None:
        if self.y - h < self.M + 20:
            self.new_page()

    def _text(self, x: float, y: float, s: str, size: float, font: str = "F1", color: RGB = (30, 30, 34)) -> None:
        r, g, b = (c / 255 for c in color)
        self.pages[-1].append(f"{r:.3f} {g:.3f} {b:.3f} rg BT /{font} {size} Tf {x:.1f} {y:.1f} Td ({_pdf_text(s)}) Tj ET")

    def fill(self, x: float, y: float, w: float, h: float, color: RGB) -> None:
        r, g, b = (c / 255 for c in color)
        self.pages[-1].append(f"{r:.3f} {g:.3f} {b:.3f} rg {x:.1f} {y:.1f} {w:.1f} {h:.1f} re f")

    def stroke(self, x0: float, y0: float, x1: float, y1: float, color: RGB = (180, 180, 190), width: float = 0.8) -> None:
        r, g, b = (c / 255 for c in color)
        self.pages[-1].append(f"{r:.3f} {g:.3f} {b:.3f} RG {width} w {x0:.1f} {y0:.1f} m {x1:.1f} {y1:.1f} l S")

    def banner(self, text: str, sub: str = "", color: RGB = (40, 70, 110)) -> None:
        self.fill(0, self.H - 110, self.W, 110, color)
        self._text(self.M, self.H - 62, text, 24, "F2", (255, 255, 255))
        if sub:
            self._text(self.M, self.H - 88, sub, 12, "F1", (225, 232, 240))
        self.y = self.H - 150

    def heading(self, text: str, size: float = 16) -> None:
        self._need(size + 24)
        self.y -= size + 8
        self._text(self.M, self.y, text, size, "F2")
        self.y -= 8

    def para(self, text: str, size: float = 11, font: str = "F1", indent: float = 0) -> None:
        for line in _wrap(text, size, self.W - 2 * self.M - indent):
            self._need(size + 4)
            self.y -= size + 4
            self._text(self.M + indent, self.y, line, size, font)
        self.y -= 6

    def bullets(self, items: list[str], size: float = 11, numbered: bool = False) -> None:
        for n, item in enumerate(items, 1):
            lines = _wrap(item, size, self.W - 2 * self.M - 18)
            for i, line in enumerate(lines):
                self._need(size + 4)
                self.y -= size + 4
                if i == 0:
                    self._text(self.M + 2, self.y, f"{n}." if numbered else "-", size)
                self._text(self.M + 18, self.y, line, size)
        self.y -= 6

    def table(self, rows: list[list[str]], widths: list[float], size: float = 10) -> None:
        """A table whose first row is its heading; widths are fractions of the line."""
        full = self.W - 2 * self.M
        xs = [self.M]
        for f in widths[:-1]:
            xs.append(xs[-1] + f * full)
        for i, row in enumerate(rows):
            self._need(size + 10)
            if i == 0:
                self.fill(self.M, self.y - size - 7, full, size + 9, (232, 236, 242))
            self.y -= size + 5
            for x, cell in zip(xs, row):
                self._text(x + 4, self.y, str(cell), size, "F2" if i == 0 else "F1")
            self.y -= 4
            self.stroke(self.M, self.y, self.M + full, self.y)
        self.y -= 10

    def chart(self, values: list[float], labels: list[str], color: RGB = (70, 120, 180), height: float = 150) -> None:
        """A bar chart, labels under the bars."""
        self._need(height + 40)
        full = self.W - 2 * self.M
        base = self.y - height
        most = max(values) or 1
        step = full / len(values)
        for i, (v, label) in enumerate(zip(values, labels)):
            h = (height - 20) * v / most
            self.fill(self.M + i * step + 6, base, step - 12, h, color)
            self._text(self.M + i * step + 6, base - 14, label, 9)
            self._text(self.M + i * step + 6, base + h + 4, f"{v:,.0f}", 8, color=(90, 90, 100))
        self.stroke(self.M, base, self.M + full, base, (120, 120, 130))
        self.y = base - 30

    def write(self) -> bytes:
        n = len(self.pages)
        objs: list[bytes] = []
        font_ids = {"F1": 3, "F2": 4, "F3": 5}
        objs.append(b"<< /Type /Catalog /Pages 2 0 R >>")
        kids = " ".join(f"{6 + 2 * i} 0 R" for i in range(n))
        objs.append(f"<< /Type /Pages /Kids [{kids}] /Count {n} >>".encode())
        for base in ("Helvetica", "Helvetica-Bold", "Helvetica-Oblique"):
            objs.append(f"<< /Type /Font /Subtype /Type1 /BaseFont /{base} /Encoding /WinAnsiEncoding >>".encode())
        fonts = " ".join(f"/{k} {v} 0 R" for k, v in font_ids.items())
        for i, ops in enumerate(self.pages):
            foot = []
            r = "0.45 0.45 0.5 rg"
            label = _pdf_text(f"{self.footer}    Page {i + 1} of {n}" if self.footer else f"Page {i + 1} of {n}")
            foot.append(f"{r} BT /F1 8 Tf {self.M} 36 Td ({label}) Tj ET")
            stream = "\n".join(ops + foot).encode("latin-1")
            objs.append(f"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 {self.W} {self.H}] /Contents {7 + 2 * i} 0 R /Resources << /Font << {fonts} >> >> >>".encode())
            objs.append(b"<< /Length %d >>\nstream\n" % len(stream) + stream + b"\nendstream")
        info = len(objs) + 1
        objs.append(f"<< /Title ({_pdf_text(self.title)}) /Producer (sample-data) >>".encode())
        out = bytearray(b"%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
        offsets = []
        for i, o in enumerate(objs, 1):
            offsets.append(len(out))
            out += b"%d 0 obj\n" % i + o + b"\nendobj\n"
        xref = len(out)
        out += b"xref\n0 %d\n0000000000 65535 f \n" % (len(objs) + 1)
        for off in offsets:
            out += b"%010d 00000 n \n" % off
        out += b"trailer\n<< /Size %d /Root 1 0 R /Info %d 0 R >>\nstartxref\n%d\n%%%%EOF\n" % (len(objs) + 1, info, xref)
        return bytes(out)


# Office files.

def _zip(parts: dict[str, str | bytes]) -> bytes:
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w", zipfile.ZIP_DEFLATED) as z:
        for name, data in parts.items():
            info = zipfile.ZipInfo(name, date_time=(2026, 1, 1, 0, 0, 0))
            info.compress_type = zipfile.ZIP_DEFLATED
            z.writestr(info, data.encode() if isinstance(data, str) else data)
    return buf.getvalue()


XML = '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>\n'
REL = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
PKG_REL = "http://schemas.openxmlformats.org/package/2006/relationships"


def _rels(items: list[tuple[str, str, str]]) -> str:
    """Relationships: (id, type's last part, target)."""
    body = "".join(f'<Relationship Id="{i}" Type="{REL}/{t}" Target="{target}"/>' for i, t, target in items)
    return f'{XML}<Relationships xmlns="{PKG_REL}">{body}</Relationships>'


def _types(defaults: dict[str, str], overrides: dict[str, str]) -> str:
    d = "".join(f'<Default Extension="{e}" ContentType="{t}"/>' for e, t in defaults.items())
    o = "".join(f'<Override PartName="{p}" ContentType="{t}"/>' for p, t in overrides.items())
    return f'{XML}<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">{d}{o}</Types>'


_BASE_TYPES = {"rels": "application/vnd.openxmlformats-package.relationships+xml", "xml": "application/xml"}


def _core(title: str, author: str) -> str:
    return (f'{XML}<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" '
            'xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" '
            'xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">'
            f"<dc:title>{escape(title)}</dc:title><dc:creator>{escape(author)}</dc:creator></cp:coreProperties>")


W_NS = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"


def _runs(runs) -> str:
    """A paragraph's runs: a string, or a list of strings and (text, "b", "i") tuples."""
    if isinstance(runs, str):
        runs = [runs]
    out = []
    for r in runs:
        text, marks = (r, ()) if isinstance(r, str) else (r[0], r[1:])
        props = ("<w:b/>" if "b" in marks else "") + ("<w:i/>" if "i" in marks else "")
        out.append(f'<w:r>{"<w:rPr>" + props + "</w:rPr>" if props else ""}<w:t xml:space="preserve">{escape(text)}</w:t></w:r>')
    return "".join(out)


def docx(title: str, author: str, blocks: list[tuple]) -> bytes:
    """A Word document. Blocks: ("title", text), ("h1", text), ("h2", text),
    ("p", runs), ("bullet", runs), ("number", runs), ("quote", runs),
    ("table", rows) with the first row its heading, and ("break",) for a new page."""
    body = []
    for b in blocks:
        kind = b[0]
        if kind in ("title", "h1", "h2"):
            style = {"title": "Title", "h1": "Heading1", "h2": "Heading2"}[kind]
            body.append(f'<w:p><w:pPr><w:pStyle w:val="{style}"/></w:pPr>{_runs(b[1])}</w:p>')
        elif kind == "p":
            body.append(f"<w:p>{_runs(b[1])}</w:p>")
        elif kind == "quote":
            body.append(f'<w:p><w:pPr><w:pStyle w:val="Quote"/></w:pPr>{_runs(b[1])}</w:p>')
        elif kind in ("bullet", "number"):
            num = 1 if kind == "bullet" else 2
            body.append(f'<w:p><w:pPr><w:pStyle w:val="ListParagraph"/><w:numPr><w:ilvl w:val="0"/><w:numId w:val="{num}"/></w:numPr></w:pPr>{_runs(b[1])}</w:p>')
        elif kind == "break":
            body.append('<w:p><w:r><w:br w:type="page"/></w:r></w:p>')
        elif kind == "table":
            rows = b[1]
            cols = len(rows[0])
            grid = "".join(f'<w:gridCol w:w="{9000 // cols}"/>' for _ in range(cols))
            trs = []
            for i, row in enumerate(rows):
                tcs = []
                for cell in row:
                    shade = '<w:shd w:val="clear" w:color="auto" w:fill="DCE6F0"/>' if i == 0 else ""
                    runs = [(str(cell), "b")] if i == 0 else str(cell)
                    tcs.append(f'<w:tc><w:tcPr><w:tcW w:w="{9000 // cols}" w:type="dxa"/>{shade}</w:tcPr><w:p>{_runs(runs)}</w:p></w:tc>')
                trs.append(f"<w:tr>{''.join(tcs)}</w:tr>")
            body.append(f'<w:tbl><w:tblPr><w:tblStyle w:val="TableGrid"/><w:tblW w:w="9000" w:type="dxa"/></w:tblPr><w:tblGrid>{grid}</w:tblGrid>{"".join(trs)}</w:tbl><w:p/>')
    document = (f'{XML}<w:document xmlns:w="{W_NS}" xmlns:r="{REL}"><w:body>{"".join(body)}'
                '<w:sectPr><w:pgSz w:w="12240" w:h="15840"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440" w:header="720" w:footer="720" w:gutter="0"/></w:sectPr>'
                "</w:body></w:document>")

    def style(sid, name, ppr="", rpr="", based="Normal"):
        return (f'<w:style w:type="paragraph" w:styleId="{sid}"><w:name w:val="{name}"/><w:basedOn w:val="{based}"/>'
                f'<w:next w:val="Normal"/><w:qFormat/><w:pPr>{ppr}</w:pPr><w:rPr>{rpr}</w:rPr></w:style>')
    styles = (f'{XML}<w:styles xmlns:w="{W_NS}">'
              '<w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:ascii="Calibri" w:hAnsi="Calibri" w:cs="Calibri"/><w:sz w:val="22"/></w:rPr></w:rPrDefault>'
              '<w:pPrDefault><w:pPr><w:spacing w:after="160" w:line="264" w:lineRule="auto"/></w:pPr></w:pPrDefault></w:docDefaults>'
              '<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/><w:qFormat/></w:style>'
              + style("Title", "Title", '<w:spacing w:after="240"/>', '<w:color w:val="1F3A5F"/><w:sz w:val="48"/>')
              + style("Heading1", "heading 1", '<w:keepNext/><w:spacing w:before="360" w:after="120"/><w:outlineLvl w:val="0"/>', '<w:b/><w:color w:val="1F3A5F"/><w:sz w:val="32"/>')
              + style("Heading2", "heading 2", '<w:keepNext/><w:spacing w:before="240" w:after="80"/><w:outlineLvl w:val="1"/>', '<w:b/><w:color w:val="2E5C8A"/><w:sz w:val="26"/>')
              + style("ListParagraph", "List Paragraph", '<w:ind w:left="720"/><w:spacing w:after="60"/>')
              + style("Quote", "Quote", '<w:ind w:left="567" w:right="567"/>', '<w:i/><w:color w:val="555555"/>')
              + '<w:style w:type="table" w:styleId="TableGrid"><w:name w:val="Table Grid"/><w:tblPr><w:tblBorders>'
              + "".join(f'<w:{e} w:val="single" w:sz="4" w:space="0" w:color="A0A8B4"/>' for e in ("top", "left", "bottom", "right", "insideH", "insideV"))
              + '</w:tblBorders><w:tblCellMar><w:left w:w="100" w:type="dxa"/><w:right w:w="100" w:type="dxa"/></w:tblCellMar></w:tblPr></w:style>'
              "</w:styles>")

    def abstract(aid, fmt, text):
        return (f'<w:abstractNum w:abstractNumId="{aid}"><w:multiLevelType w:val="singleLevel"/>'
                f'<w:lvl w:ilvl="0"><w:start w:val="1"/><w:numFmt w:val="{fmt}"/><w:lvlText w:val="{text}"/><w:lvlJc w:val="left"/>'
                '<w:pPr><w:ind w:left="720" w:hanging="360"/></w:pPr></w:lvl></w:abstractNum>')
    numbering = (f'{XML}<w:numbering xmlns:w="{W_NS}">' + abstract(0, "bullet", "•") + abstract(1, "decimal", "%1.")
                 + '<w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num><w:num w:numId="2"><w:abstractNumId w:val="1"/></w:num></w:numbering>')
    wml = "application/vnd.openxmlformats-officedocument.wordprocessingml"
    return _zip({
        "[Content_Types].xml": _types(_BASE_TYPES, {
            "/word/document.xml": f"{wml}.document.main+xml", "/word/styles.xml": f"{wml}.styles+xml",
            "/word/numbering.xml": f"{wml}.numbering+xml", "/docProps/core.xml": "application/vnd.openxmlformats-package.core-properties+xml"}),
        "_rels/.rels": f'{XML}<Relationships xmlns="{PKG_REL}"><Relationship Id="rId1" Type="{REL}/officeDocument" Target="word/document.xml"/>'
                       '<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/></Relationships>',
        "word/document.xml": document,
        "word/styles.xml": styles,
        "word/numbering.xml": numbering,
        "word/_rels/document.xml.rels": _rels([("rId1", "styles", "styles.xml"), ("rId2", "numbering", "numbering.xml")]),
        "docProps/core.xml": _core(title, author),
    })


class F:
    """A formula in a sheet, with the value Excel would have worked out (what viewers show)."""

    def __init__(self, formula: str, value: float | str, style: str = ""):
        self.formula, self.value, self.style = formula, value, style


class N:
    """A number with a format: money, percent, date (days since 1899-12-30) or int."""

    def __init__(self, value: float, style: str):
        self.value, self.style = value, style


def _col(i: int) -> str:
    s = ""
    i += 1
    while i:
        i, r = divmod(i - 1, 26)
        s = chr(65 + r) + s
    return s


_XF = {"": 0, "bold": 1, "money": 2, "bold-money": 3, "date": 4, "percent": 5, "int": 6, "bold-int": 7}


def excel_day(year: int, month: int, day: int) -> int:
    import datetime as _dt
    return (_dt.date(year, month, day) - _dt.date(1899, 12, 30)).days


def xlsx(title: str, author: str, sheets: list[tuple[str, list[float], list[list]]]) -> bytes:
    """A workbook: sheets are (name, column widths, rows). A cell is None, a
    string, a number, N (a formatted number) or F (a formula). The first row
    of each sheet is bold."""
    parts: dict[str, str] = {}
    for si, (name, widths, rows) in enumerate(sheets, 1):
        cols = "".join(f'<col min="{i + 1}" max="{i + 1}" width="{w}" customWidth="1"/>' for i, w in enumerate(widths))
        xml_rows = []
        for ri, row in enumerate(rows, 1):
            cells = []
            for ci, v in enumerate(row):
                ref = f"{_col(ci)}{ri}"
                bold = ri == 1
                if v is None:
                    continue
                if isinstance(v, F):
                    s = _XF[("bold-" if bold and v.style in ("money", "int") else "") + v.style] if v.style else (1 if bold else 0)
                    if isinstance(v.value, str):
                        cells.append(f'<c r="{ref}" s="{s}" t="str"><f>{escape(v.formula)}</f><v>{escape(v.value)}</v></c>')
                    else:
                        cells.append(f'<c r="{ref}" s="{s}"><f>{escape(v.formula)}</f><v>{round(v.value, 6)}</v></c>')
                elif isinstance(v, N):
                    s = _XF[("bold-" if bold and v.style in ("money", "int") else "") + v.style]
                    cells.append(f'<c r="{ref}" s="{s}"><v>{v.value}</v></c>')
                elif isinstance(v, (int, float)) and not isinstance(v, bool):
                    cells.append(f'<c r="{ref}" s="{1 if bold else 0}"><v>{v}</v></c>')
                else:
                    cells.append(f'<c r="{ref}" s="{1 if bold else 0}" t="inlineStr"><is><t xml:space="preserve">{escape(str(v))}</t></is></c>')
            xml_rows.append(f'<row r="{ri}">{"".join(cells)}</row>')
        parts[f"xl/worksheets/sheet{si}.xml"] = (
            f'{XML}<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="{REL}">'
            '<sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews>'
            f'<sheetFormatPr defaultRowHeight="15"/><cols>{cols}</cols><sheetData>{"".join(xml_rows)}</sheetData></worksheet>')
    sml = "application/vnd.openxmlformats-officedocument.spreadsheetml"
    workbook = (f'{XML}<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="{REL}"><sheets>'
                + "".join(f'<sheet name="{escape(n)}" sheetId="{i}" r:id="rId{i}"/>' for i, (n, _, _) in enumerate(sheets, 1))
                + "</sheets><calcPr calcId=\"191029\" fullCalcOnLoad=\"1\"/></workbook>")
    n = len(sheets)
    styles = (f'{XML}<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">'
              '<numFmts count="1"><numFmt numFmtId="164" formatCode="&quot;$&quot;#,##0.00"/></numFmts>'
              '<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts>'
              '<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>'
              '<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>'
              '<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>'
              '<cellXfs count="8">'
              '<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>'
              '<xf numFmtId="0" fontId="1" fillId="0" borderId="0" xfId="0" applyFont="1"/>'
              '<xf numFmtId="164" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>'
              '<xf numFmtId="164" fontId="1" fillId="0" borderId="0" xfId="0" applyNumberFormat="1" applyFont="1"/>'
              '<xf numFmtId="14" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>'
              '<xf numFmtId="9" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>'
              '<xf numFmtId="3" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>'
              '<xf numFmtId="3" fontId="1" fillId="0" borderId="0" xfId="0" applyNumberFormat="1" applyFont="1"/>'
              '</cellXfs><cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles></styleSheet>')
    parts.update({
        "[Content_Types].xml": _types(_BASE_TYPES, {
            "/xl/workbook.xml": f"{sml}.sheet.main+xml", "/xl/styles.xml": f"{sml}.styles+xml",
            "/docProps/core.xml": "application/vnd.openxmlformats-package.core-properties+xml",
            **{f"/xl/worksheets/sheet{i}.xml": f"{sml}.worksheet+xml" for i in range(1, n + 1)}}),
        "_rels/.rels": f'{XML}<Relationships xmlns="{PKG_REL}"><Relationship Id="rId1" Type="{REL}/officeDocument" Target="xl/workbook.xml"/>'
                       '<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/></Relationships>',
        "xl/workbook.xml": workbook,
        "xl/_rels/workbook.xml.rels": _rels([(f"rId{i}", "worksheet", f"worksheets/sheet{i}.xml") for i in range(1, n + 1)]
                                            + [(f"rId{n + 1}", "styles", "styles.xml")]),
        "xl/styles.xml": styles,
        "docProps/core.xml": _core(title, author),
    })
    order = ["[Content_Types].xml", "_rels/.rels", "xl/workbook.xml", "xl/_rels/workbook.xml.rels", "xl/styles.xml", "docProps/core.xml"]
    return _zip({k: parts[k] for k in order + [k for k in parts if k not in order]})


P_NS = "http://schemas.openxmlformats.org/presentationml/2006/main"
A_NS = "http://schemas.openxmlformats.org/drawingml/2006/main"
_EMU = 12700  # a point


def _shape(sid: int, name: str, x: float, y: float, w: float, h: float, paras: list[tuple[str, float, bool, str]],
           fill: str | None = None) -> str:
    """A text box; sizes in points, paras are (text, size, bold, hex color)."""
    sp_fill = f'<a:solidFill><a:srgbClr val="{fill}"/></a:solidFill>' if fill else "<a:noFill/>"
    ps = "".join(
        f'<a:p><a:r><a:rPr lang="en-US" sz="{int(size * 100)}" b="{1 if bold else 0}" dirty="0"><a:solidFill><a:srgbClr val="{color}"/></a:solidFill></a:rPr>'
        f"<a:t>{escape(text)}</a:t></a:r></a:p>" for text, size, bold, color in paras)
    return (f'<p:sp><p:nvSpPr><p:cNvPr id="{sid}" name="{escape(name)}"/><p:cNvSpPr txBox="1"/><p:nvPr/></p:nvSpPr>'
            f'<p:spPr><a:xfrm><a:off x="{int(x * _EMU)}" y="{int(y * _EMU)}"/><a:ext cx="{int(w * _EMU)}" cy="{int(h * _EMU)}"/></a:xfrm>'
            f'<a:prstGeom prst="rect"><a:avLst/></a:prstGeom>{sp_fill}</p:spPr>'
            f'<p:txBody><a:bodyPr wrap="square" lIns="91440" tIns="45720" rIns="91440" bIns="45720"><a:normAutofit/></a:bodyPr><a:lstStyle/>{ps}</p:txBody></p:sp>')


_TREE_START = ('<p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr>'
               '<p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/><a:chOff x="0" y="0"/><a:chExt cx="0" cy="0"/></a:xfrm></p:grpSpPr>')

_THEME = (f'{XML}<a:theme xmlns:a="{A_NS}" name="Sample"><a:themeElements>'
          '<a:clrScheme name="Sample"><a:dk1><a:sysClr val="windowText" lastClr="000000"/></a:dk1><a:lt1><a:sysClr val="window" lastClr="FFFFFF"/></a:lt1>'
          '<a:dk2><a:srgbClr val="1F3A5F"/></a:dk2><a:lt2><a:srgbClr val="EEF2F6"/></a:lt2>'
          + "".join(f'<a:accent{i}><a:srgbClr val="{c}"/></a:accent{i}>' for i, c in enumerate(["2E6DA4", "D9822B", "3C8D5A", "B0413E", "6B4FA0", "2A9D8F"], 1))
          + '<a:hlink><a:srgbClr val="2E6DA4"/></a:hlink><a:folHlink><a:srgbClr val="6B4FA0"/></a:folHlink></a:clrScheme>'
          '<a:fontScheme name="Sample"><a:majorFont><a:latin typeface="Calibri"/><a:ea typeface=""/><a:cs typeface=""/></a:majorFont>'
          '<a:minorFont><a:latin typeface="Calibri"/><a:ea typeface=""/><a:cs typeface=""/></a:minorFont></a:fontScheme>'
          '<a:fmtScheme name="Sample"><a:fillStyleLst>' + '<a:solidFill><a:schemeClr val="phClr"/></a:solidFill>' * 3
          + '</a:fillStyleLst><a:lnStyleLst>' + '<a:ln w="9525"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:ln>' * 3
          + '</a:lnStyleLst><a:effectStyleLst>' + '<a:effectStyle><a:effectLst/></a:effectStyle>' * 3
          + '</a:effectStyleLst><a:bgFillStyleLst>' + '<a:solidFill><a:schemeClr val="phClr"/></a:solidFill>' * 3
          + '</a:bgFillStyleLst></a:fmtScheme></a:themeElements><a:objectDefaults/><a:extraClrSchemeLst/></a:theme>')


def pptx(title: str, author: str, slides: list[tuple[str, list[str]]], accent: str = "1F3A5F") -> bytes:
    """A 16:9 deck: each slide a title and bullet lines; the first is the title slide, its lines a subtitle."""
    W, H = 720, 405
    parts: dict[str, str] = {}
    for i, (head, lines) in enumerate(slides, 1):
        if i == 1:
            shapes = (_shape(2, "Band", 0, 0, W, H, [("", 10, False, "FFFFFF")], fill=accent)
                      + _shape(3, "Title", 48, 130, W - 96, 80, [(head, 36, True, "FFFFFF")])
                      + _shape(4, "Subtitle", 48, 215, W - 96, 90, [(line, 18, False, "DDE6F0") for line in lines]))
        else:
            shapes = (_shape(2, "Bar", 0, 0, W, 8, [("", 4, False, "FFFFFF")], fill=accent)
                      + _shape(3, "Title", 40, 28, W - 80, 56, [(head, 28, True, accent)])
                      + _shape(4, "Body", 40, 96, W - 80, H - 130, [("•  " + line, 18, False, "333333") for line in lines])
                      + _shape(5, "Number", W - 80, H - 34, 60, 24, [(str(i), 10, False, "8090A0")]))
        parts[f"ppt/slides/slide{i}.xml"] = (f'{XML}<p:sld xmlns:a="{A_NS}" xmlns:r="{REL}" xmlns:p="{P_NS}"><p:cSld><p:spTree>{_TREE_START}{shapes}</p:spTree></p:cSld>'
                                            '<p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sld>')
        parts[f"ppt/slides/_rels/slide{i}.xml.rels"] = _rels([("rId1", "slideLayout", "../slideLayouts/slideLayout1.xml")])
    n = len(slides)
    pml = "application/vnd.openxmlformats-officedocument.presentationml"
    presentation = (f'{XML}<p:presentation xmlns:a="{A_NS}" xmlns:r="{REL}" xmlns:p="{P_NS}" saveSubsetFonts="1">'
                    '<p:sldMasterIdLst><p:sldMasterId id="2147483648" r:id="rId1"/></p:sldMasterIdLst>'
                    '<p:sldIdLst>' + "".join(f'<p:sldId id="{255 + i}" r:id="rId{i + 1}"/>' for i in range(1, n + 1)) + "</p:sldIdLst>"
                    f'<p:sldSz cx="{W * _EMU}" cy="{H * _EMU}"/><p:notesSz cx="6858000" cy="9144000"/>'
                    '<p:defaultTextStyle><a:defPPr><a:defRPr lang="en-US"/></a:defPPr></p:defaultTextStyle></p:presentation>')
    clr_map = ('<p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" '
               'accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/>')
    master = (f'{XML}<p:sldMaster xmlns:a="{A_NS}" xmlns:r="{REL}" xmlns:p="{P_NS}"><p:cSld><p:bg><p:bgRef idx="1001"><a:schemeClr val="bg1"/></p:bgRef></p:bg>'
              f'<p:spTree>{_TREE_START}</p:spTree></p:cSld>{clr_map}'
              '<p:sldLayoutIdLst><p:sldLayoutId id="2147483649" r:id="rId1"/></p:sldLayoutIdLst>'
              '<p:txStyles><p:titleStyle><a:lvl1pPr><a:defRPr sz="3200"/></a:lvl1pPr></p:titleStyle><p:bodyStyle><a:lvl1pPr><a:defRPr sz="1800"/></a:lvl1pPr></p:bodyStyle>'
              '<p:otherStyle><a:lvl1pPr><a:defRPr sz="1800"/></a:lvl1pPr></p:otherStyle></p:txStyles></p:sldMaster>')
    layout = (f'{XML}<p:sldLayout xmlns:a="{A_NS}" xmlns:r="{REL}" xmlns:p="{P_NS}" type="blank" preserve="1"><p:cSld name="Blank">'
              f'<p:spTree>{_TREE_START}</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sldLayout>')
    parts.update({
        "[Content_Types].xml": _types(_BASE_TYPES, {
            "/ppt/presentation.xml": f"{pml}.presentation.main+xml",
            "/ppt/slideMasters/slideMaster1.xml": f"{pml}.slideMaster+xml",
            "/ppt/slideLayouts/slideLayout1.xml": f"{pml}.slideLayout+xml",
            "/ppt/theme/theme1.xml": "application/vnd.openxmlformats-officedocument.theme+xml",
            "/docProps/core.xml": "application/vnd.openxmlformats-package.core-properties+xml",
            **{f"/ppt/slides/slide{i}.xml": f"{pml}.slide+xml" for i in range(1, n + 1)}}),
        "_rels/.rels": f'{XML}<Relationships xmlns="{PKG_REL}"><Relationship Id="rId1" Type="{REL}/officeDocument" Target="ppt/presentation.xml"/>'
                       '<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/></Relationships>',
        "ppt/presentation.xml": presentation,
        "ppt/_rels/presentation.xml.rels": _rels([("rId1", "slideMaster", "slideMasters/slideMaster1.xml")]
                                                 + [(f"rId{i + 1}", "slide", f"slides/slide{i}.xml") for i in range(1, n + 1)]
                                                 + [(f"rId{n + 2}", "theme", "theme/theme1.xml")]),
        "ppt/slideMasters/slideMaster1.xml": master,
        "ppt/slideMasters/_rels/slideMaster1.xml.rels": _rels([("rId1", "slideLayout", "../slideLayouts/slideLayout1.xml"), ("rId2", "theme", "../theme/theme1.xml")]),
        "ppt/slideLayouts/slideLayout1.xml": layout,
        "ppt/slideLayouts/_rels/slideLayout1.xml.rels": _rels([("rId1", "slideMaster", "../slideMasters/slideMaster1.xml")]),
        "ppt/theme/theme1.xml": _THEME,
        "docProps/core.xml": _core(title, author),
    })
    order = ["[Content_Types].xml", "_rels/.rels", "ppt/presentation.xml", "ppt/_rels/presentation.xml.rels"]
    return _zip({k: parts[k] for k in order + [k for k in parts if k not in order]})


# Sound.

NOTES = {n: i for i, n in enumerate(["C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"])}


def freq(note: str) -> float:
    """A note's pitch: "A4" is 440 Hz."""
    name, octave = note[:-1], int(note[-1])
    return 440 * 2 ** ((NOTES[name] + 12 * (octave - 4) - 9) / 12)


def melody_wav(notes: list[tuple[str | None, float]], tempo: int = 100, rate: int = 22050) -> bytes:
    """A tune as a 16-bit mono WAV: (note or None for a rest, beats), played
    with a soft piano-like decay and a quiet octave above."""
    beat = 60 / tempo
    samples = []
    for note, beats in notes:
        n = int(rate * beats * beat)
        f = freq(note) if note else 0
        for i in range(n):
            t = i / rate
            if not f:
                samples.append(0)
                continue
            env = min(t / 0.01, 1) * math.exp(-3 * t) * (1 - max(0, (i - n + 400) / 400))
            v = math.sin(2 * math.pi * f * t) + 0.3 * math.sin(4 * math.pi * f * t) + 0.1 * math.sin(6 * math.pi * f * t)
            samples.append(int(9000 * env * v))
    data = struct.pack(f"<{len(samples)}h", *samples)
    return (b"RIFF" + struct.pack("<I", 36 + len(data)) + b"WAVEfmt " + struct.pack("<IHHIIHH", 16, 1, 1, rate, rate * 2, 2, 16)
            + b"data" + struct.pack("<I", len(data)) + data)
