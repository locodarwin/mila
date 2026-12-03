"""The demo workspaces' pictures, drawn on sample_files.Canvas or written
as SVG, and the JPEG, audio and video files that --make-media has ffmpeg
encode into scripts/sample-media.
"""

from __future__ import annotations

import math
import shutil
import subprocess
from pathlib import Path

from sample_files import Canvas, melody_wav

MEDIA = Path(__file__).resolve().parent / "sample-media"


def _mix(a, b, t):
    return tuple(round(x + (y - x) * t) for x, y in zip(a, b))


# Scenes.

def kitchen(after: bool, width: int = 640, height: int = 420) -> Canvas:
    """A kitchen wall: before (oak, beige, one dim light) or after (white
    shakers, a long counter, pendant lights, an island)."""
    c = Canvas(width, height, (236, 226, 204) if not after else (244, 243, 239))
    wall = (226, 214, 186) if not after else (240, 239, 234)
    c.rect(0, 0, width, 300, wall)
    # Window with a garden behind it.
    c.rect(250, 52, 150, 110, (250, 250, 250))
    c.gradient(258, 60, 134, 94, (150, 195, 235), (205, 230, 245))
    c.ellipse(300, 150, 60, 26, (96, 150, 90))
    c.ellipse(360, 154, 50, 20, (80, 130, 80))
    c.rect(323, 60, 4, 94, (250, 250, 250))
    # Upper cabinets.
    upper = (176, 132, 82) if not after else (252, 252, 250)
    edge = (140, 100, 60) if not after else (214, 214, 210)
    for x in (24, 112, 420, 508):
        c.rect(x, 40, 84, 120, edge)
        c.rect(x + 4, 44, 76, 112, upper)
        c.rect(x + 12, 52, 60, 96, _mix(upper, edge, 0.25) if after else (190, 146, 94))
        c.rect(x + (64 if x < 300 else 12), 134, 4, 14, (90, 90, 96))
    # Backsplash.
    if after:
        for row in range(6):
            for col in range(40):
                x = col * 16 + (8 if row % 2 else 0) - 8
                c.rect(x + 1, 182 + row * 10 + 1, 14, 8, (222, 232, 236) if (row + col) % 5 else (206, 220, 228))
    else:
        for row in range(3):
            for col in range(28):
                c.rect(col * 24 + 1, 178 + row * 20 + 1, 22, 18, (214, 200, 160) if (row + col) % 2 else (200, 186, 150))
    # Counter and base cabinets.
    counter = (130, 112, 92) if not after else (64, 70, 78)
    c.rect(0, 240, width, 14, counter)
    base = (168, 124, 76) if not after else (60, 92, 120)
    c.rect(0, 254, width, 120, base)
    for x in range(10, width, 78):
        c.rect(x, 262, 70, 104, _mix(base, (0, 0, 0), 0.12))
        c.rect(x + 4, 266, 62, 96, base)
        c.rect(x + 28, 274, 14, 4, (200, 190, 150) if not after else (210, 210, 214))
    # Sink under the window and a faucet.
    c.rect(276, 236, 98, 6, (180, 186, 190))
    c.line(325, 236, 325, 214, 4, (160, 166, 172))
    c.line(325, 214, 338, 214, 4, (160, 166, 172))
    # Floor.
    c.rect(0, 374, width, height - 374, (150, 120, 90) if not after else (196, 168, 132))
    for x in range(0, width, 64):
        c.rect(x, 374, 2, height - 374, _mix((196, 168, 132), (0, 0, 0), 0.15) if after else (130, 104, 78))
    if after:
        # Pendants and an island in front.
        for x in (190, 320, 450):
            c.line(x, 0, x, 30, 2, (50, 50, 55))
            c.polygon([(x - 18, 46), (x - 8, 28), (x + 8, 28), (x + 18, 46)], (36, 40, 46))
            c.ellipse(x, 47, 14, 3, (255, 236, 180))
        c.rect(150, 330, 340, 12, (70, 76, 84))
        c.rect(160, 342, 320, 70, (236, 236, 232))
        c.rect(170, 350, 300, 54, (226, 226, 222))
        for x in (200, 300, 400):
            c.line(x, 360, x - 6, 412, 4, (40, 40, 44))
            c.line(x + 30, 360, x + 36, 412, 4, (40, 40, 44))
            c.ellipse(x + 15, 356, 24, 6, (40, 40, 44))
    else:
        c.circle(325, 22, 16, (250, 236, 190))
        c.rect(0, 0, width, 6, (200, 190, 160))
    return c


def tokyo(width: int = 560, height: int = 320) -> Canvas:
    c = Canvas(width, height)
    c.gradient(0, 0, width, height, (52, 40, 96), (246, 150, 100))
    c.circle(440, 210, 26, (255, 214, 150))
    # A tall lattice tower, then blocks of buildings with lit windows.
    c.polygon([(118, 300), (136, 70), (144, 70), (162, 300)], (230, 80, 60))
    c.rect(134, 120, 12, 8, (250, 250, 250))
    c.rect(130, 190, 20, 8, (250, 250, 250))
    c.line(140, 70, 140, 20, 2, (230, 80, 60))
    widths = [38, 52, 30, 64, 44, 36, 58, 40, 50, 34, 60, 42]
    heights = [150, 110, 190, 130, 220, 160, 120, 200, 140, 175, 115, 160]
    x = 0
    for i, (w, h) in enumerate(zip(widths * 2, heights * 2)):
        if x > width:
            break
        shade = _mix((34, 30, 60), (70, 60, 100), (i * 37 % 10) / 10)
        c.rect(x, height - h, w - 2, h, shade)
        for wy in range(height - h + 10, height - 10, 14):
            for wx in range(x + 6, x + w - 8, 10):
                if (wx * 7 + wy * 3 + i) % 5 < 2:
                    c.rect(wx, wy, 5, 7, (255, 220, 140))
        x += w
    return c


def hakone(width: int = 560, height: int = 320) -> Canvas:
    c = Canvas(width, height)
    c.gradient(0, 0, width, 200, (120, 170, 225), (220, 235, 245))
    c.polygon([(80, 200), (280, 46), (480, 200)], (92, 108, 150))
    c.polygon([(236, 80), (280, 46), (324, 80), (306, 92), (290, 82), (272, 96), (254, 84)], (250, 250, 252))
    c.polygon([(0, 200), (120, 150), (220, 200)], (70, 110, 80))
    c.polygon([(360, 200), (470, 140), (560, 180), (560, 200)], (62, 100, 72))
    # The lake, with the mountain in it.
    c.gradient(0, 200, width, 120, (90, 140, 190), (50, 90, 140))
    c.polygon([(80, 200), (280, 300), (480, 200)], (80, 110, 150))
    for y in range(210, 320, 12):
        c.rect(40 + y % 50, y, 120, 2, (140, 180, 215))
        c.rect(330 - y % 40, y + 4, 90, 2, (140, 180, 215))
    # A red gate standing in the water.
    red = (210, 50, 40)
    c.rect(452, 150, 8, 100, red)
    c.rect(500, 150, 8, 100, red)
    c.rect(440, 146, 80, 9, red)
    c.rect(446, 164, 68, 6, red)
    c.polygon([(436, 146), (524, 146), (530, 138), (430, 138)], (40, 30, 30))
    return c


def kyoto(width: int = 560, height: int = 320) -> Canvas:
    c = Canvas(width, height)
    c.gradient(0, 0, width, height, (250, 226, 196), (240, 200, 170))
    c.rect(0, 250, width, 70, (150, 130, 110))
    # A five-story pagoda.
    cx = 300
    for i in range(5):
        y = 236 - i * 40
        w = 120 - i * 16
        c.rect(cx - w / 2 + 14, y - 26, w - 28, 26, (190, 150, 110))
        c.polygon([(cx - w / 2 - 10, y - 22), (cx + w / 2 + 10, y - 22), (cx + w / 2 - 8, y - 38), (cx - w / 2 + 8, y - 38)], (60, 54, 56))
    c.line(cx, 60, cx, 20, 4, (180, 150, 80))
    c.rect(cx - 50, 236, 100, 14, (120, 100, 90))
    # Maples.
    for x, y, r in [(80, 200, 60), (140, 230, 46), (40, 250, 40), (480, 210, 58), (530, 240, 44), (430, 250, 38)]:
        c.line(x, y + r * 0.5, x, 260, 8, (90, 60, 40))
        for dx, dy, k in [(0, 0, 1), (-r * 0.5, r * 0.2, 0.7), (r * 0.5, r * 0.2, 0.7), (0, -r * 0.45, 0.65)]:
            c.circle(x + dx, y + dy, r * k * 0.7, (200 + int(dx) % 40, 70, 40))
    return c


def osaka(width: int = 560, height: int = 320) -> Canvas:
    c = Canvas(width, height)
    c.gradient(0, 0, width, 200, (20, 24, 50), (60, 40, 90))
    for x in range(0, width, 70):
        h = 120 + (x * 13) % 60
        c.rect(x, 200 - h, 66, h, (30, 30, 50))
    signs = [(20, 60, (250, 80, 120)), (100, 40, (80, 220, 250)), (180, 80, (250, 220, 80)), (260, 50, (120, 250, 140)),
             (340, 70, (250, 120, 60)), (420, 46, (200, 110, 250)), (490, 90, (80, 200, 250))]
    for x, y, col in signs:
        c.rect(x, y, 44, 80, col)
        c.rect(x + 6, y + 6, 32, 68, _mix(col, (255, 255, 255), 0.4))
    # The canal, with the signs in it.
    c.gradient(0, 200, width, 120, (24, 28, 60), (10, 12, 30))
    for x, y, col in signs:
        for k in range(6):
            c.rect(x + (k % 3) * 4, 214 + k * 14, 40 - k * 4, 4, _mix(col, (24, 28, 60), 0.35 + k * 0.1))
    for x in range(30, width, 60):
        c.line(x, 196, x + 30, 196, 3, (240, 200, 120))
    return c


def route_map(progress: float | None = None, width: int = 480, height: int = 320) -> Canvas:
    """A long-run route through a park and along a river; progress (0 to 1) puts the runner on it."""
    c = Canvas(width, height, (232, 236, 224))
    c.polygon([(0, 180), (120, 150), (260, 200), (480, 170), (480, 230), (260, 250), (120, 210), (0, 230)], (150, 196, 230))
    for x, y, r in [(80, 70, 50), (200, 90, 40), (380, 60, 60), (420, 280, 50), (60, 290, 40)]:
        c.circle(x, y, r, (196, 220, 180))
    for y in range(20, height, 60):
        c.rect(0, y, width, 3, (250, 250, 250))
    for x in range(30, width, 90):
        c.rect(x, 0, 3, height, (250, 250, 250))
    path = route_points()
    for (x0, y0), (x1, y1) in zip(path, path[1:]):
        c.line(x0, y0, x1, y1, 6, (230, 90, 60))
    for i in range(0, len(path), 6):
        c.circle(*path[i], 4, (255, 255, 255))
    c.circle(*path[0], 9, (40, 150, 80))
    c.circle(*path[-1], 9, (40, 40, 48))
    if progress is not None:
        x, y = along(path, progress)
        c.circle(x, y, 12, (255, 255, 255))
        c.circle(x, y, 8, (40, 100, 220))
    return c


def route_points() -> list[tuple[float, float]]:
    pts = []
    for i in range(49):
        t = i / 48
        x = 40 + 400 * t
        y = 150 + 70 * math.sin(t * math.pi * 2.2) + 20 * math.sin(t * 13)
        pts.append((x, y))
    return pts


def along(path, t):
    lengths = [math.dist(a, b) for a, b in zip(path, path[1:])]
    goal = sum(lengths) * t
    for (a, b), d in zip(zip(path, path[1:]), lengths):
        if goal <= d:
            k = goal / d if d else 0
            return a[0] + (b[0] - a[0]) * k, a[1] + (b[1] - a[1]) * k
        goal -= d
    return path[-1]


def bike(c: Canvas, x: float, y: float, s: float = 1.0, frame=(30, 110, 90), angle: float = 0.0) -> None:
    """A bicycle whose rear wheel touches the ground at (x, y)."""
    r = 62 * s
    rear, front = (x, y - r), (x + 210 * s, y - r)
    crank = (x + 92 * s, y - r + 4 * s)
    seat = (x + 70 * s, y - r - 92 * s)
    head = (x + 182 * s, y - r - 80 * s)
    for cx, cy in (rear, front):
        c.ring(cx, cy, r, 7 * s, (34, 34, 38))
        c.ring(cx, cy, r - 7 * s, 3 * s, (180, 184, 190))
        for k in range(16):
            a = angle + k * math.pi / 8
            c.line(cx, cy, cx + (r - 9 * s) * math.cos(a), cy + (r - 9 * s) * math.sin(a), 1.2 * s, (150, 154, 160), False)
        c.circle(cx, cy, 6 * s, (90, 94, 100))
    w = 7 * s
    for a, b in [(rear, crank), (rear, seat), (seat, crank), (seat, head), (crank, head), (head, front)]:
        c.line(*a, *b, w, frame)
    c.line(seat[0], seat[1], seat[0] - 6 * s, seat[1] - 20 * s, 5 * s, (60, 60, 66))
    c.polygon([(seat[0] - 30 * s, seat[1] - 24 * s), (seat[0] + 16 * s, seat[1] - 26 * s), (seat[0] + 14 * s, seat[1] - 18 * s), (seat[0] - 26 * s, seat[1] - 16 * s)], (30, 30, 34))
    c.line(head[0], head[1], head[0] - 4 * s, head[1] - 22 * s, 5 * s, (60, 60, 66))
    c.line(head[0] - 4 * s, head[1] - 22 * s, head[0] - 34 * s, head[1] - 26 * s, 5 * s, (40, 40, 44))
    c.circle(*crank, 13 * s, (120, 124, 130))
    c.line(crank[0], crank[1], crank[0] + 18 * s, crank[1] + 24 * s, 5 * s, (60, 60, 66))


def product_shot(frame=(30, 110, 90), width: int = 640, height: int = 420) -> Canvas:
    c = Canvas(width, height)
    c.gradient(0, 0, width, height, (250, 250, 250), (228, 230, 234))
    c.ellipse(320, 362, 250, 14, (200, 202, 206))
    bike(c, 194, 360, 1.2, frame)
    return c


def storefront(width: int = 640, height: int = 420) -> Canvas:
    """The new shop's front, as the architect's rendering showed it."""
    c = Canvas(width, height)
    c.gradient(0, 0, width, 260, (150, 196, 236), (226, 238, 246))
    c.rect(0, 330, width, 90, (170, 170, 168))
    c.rect(0, 322, width, 10, (200, 200, 196))
    # The building: brick, a sign band, two windows, a door, an awning.
    c.rect(40, 60, 560, 270, (166, 84, 60))
    for y in range(64, 330, 10):
        for x in range(40 + (y // 10 % 2) * 12, 600, 24):
            c.rect(x, y, min(22, 600 - x), 1, (150, 74, 54))
    c.rect(40, 50, 560, 14, (90, 50, 40))
    c.rect(80, 90, 480, 50, (36, 64, 58))
    for i, x in enumerate(range(110, 530, 30)):
        c.rect(x, 104, 20, 22, (240, 226, 180) if i % 4 else (210, 170, 90))
    for x0 in (70, 380):
        c.rect(x0, 170, 190, 150, (70, 80, 90))
        c.gradient(x0 + 6, 176, 178, 138, (180, 210, 230), (120, 150, 170))
        bike(c, x0 + 24, 306, 0.55, (220, 90, 50) if x0 < 300 else (40, 120, 200))
    c.rect(282, 170, 76, 150, (52, 60, 66))
    c.rect(290, 178, 60, 136, (150, 180, 200))
    c.circle(342, 250, 3, (230, 210, 140))
    for i in range(10):
        c.polygon([(60 + i * 52, 150), (112 + i * 52, 150), (112 + i * 52, 166), (60 + i * 52, 166)], (36, 64, 58) if i % 2 else (236, 230, 214))
    # Trees and a bike rack on the sidewalk.
    for x in (20, 620):
        c.line(x, 330, x, 250, 8, (100, 74, 50))
        c.circle(x, 220, 44, (90, 140, 80))
    for x in range(250, 400, 40):
        c.ring(x, 336, 16, 3, (90, 90, 96))
    return c


def wheel_frame(angle: float, width: int = 320, height: int = 240) -> Canvas:
    """A wheel spinning in a truing stand: one frame of the training video."""
    c = Canvas(width, height)
    c.gradient(0, 0, width, height, (60, 64, 72), (34, 36, 42))
    c.rect(60, 200, 200, 14, (120, 124, 130))
    cx, cy, r = 160, 118, 92
    c.line(90, 204, cx, cy, 10, (150, 40, 40))
    c.line(230, 204, cx, cy, 10, (150, 40, 40))
    c.ring(cx, cy, r, 8, (24, 24, 26))
    c.ring(cx, cy, r - 8, 4, (196, 200, 206))
    for k in range(32):
        a = angle + k * math.pi / 16
        lean = 0.3 if k % 2 else -0.3
        c.line(cx + 9 * math.cos(a + lean), cy + 9 * math.sin(a + lean),
               cx + (r - 12) * math.cos(a), cy + (r - 12) * math.sin(a), 1.4, (176, 180, 188), False)
    c.circle(cx, cy, 14, (110, 114, 120))
    c.circle(cx, cy, 5, (40, 40, 44))
    # The caliper that shows a wobble.
    c.line(282, 204, 282, cy, 6, (150, 40, 40))
    c.rect(272, cy - 8, 20, 16, (230, 200, 60))
    c.line(274, cy, cx + r + 3 + 3 * math.sin(angle * 3), cy, 3, (230, 200, 60))
    return c


# SVG.

def svg_floor_plan(title: str, rooms: list[tuple[str, float, float, float, float, str]], width: int = 640, height: int = 420,
                   notes: list[str] = ()) -> bytes:
    """A floor plan: rooms are (label, x, y, w, h, fill), in a 640 by 420 drawing."""
    parts = [f'<svg xmlns="http://www.w3.org/2000/svg" width="{width}" height="{height}" viewBox="0 0 {width} {height}" font-family="Helvetica, Arial, sans-serif">',
             f'<title>{title}</title>', '<rect width="100%" height="100%" fill="#fbfaf7"/>',
             '<defs><pattern id="grid" width="20" height="20" patternUnits="userSpaceOnUse"><path d="M 20 0 L 0 0 0 20" fill="none" stroke="#e8e4dc" stroke-width="1"/></pattern></defs>',
             f'<rect x="20" y="40" width="{width - 40}" height="{height - 70}" fill="url(#grid)"/>',
             f'<text x="20" y="26" font-size="16" font-weight="bold" fill="#2b2b30">{title}</text>']
    for label, x, y, w, h, fill in rooms:
        parts.append(f'<rect x="{x}" y="{y}" width="{w}" height="{h}" fill="{fill}" stroke="#3a3a40" stroke-width="3"/>')
        lines = label.split("|")
        for i, line in enumerate(lines):
            parts.append(f'<text x="{x + w / 2}" y="{y + h / 2 + (i - (len(lines) - 1) / 2) * 15 + 4}" font-size="{12 if i else 13}" '
                         f'text-anchor="middle" fill="#2b2b30"{" font-weight=\"bold\"" if i == 0 else ""}>{line}</text>')
    for i, n in enumerate(notes):
        parts.append(f'<text x="24" y="{height - 12 - (len(notes) - 1 - i) * 14}" font-size="11" fill="#6a6a72">{n}</text>')
    parts.append('</svg>')
    return "\n".join(parts).encode()


def svg_bars(title: str, labels: list[str], series: list[tuple[str, list[float], str]], unit: str = "",
             width: int = 640, height: int = 360) -> bytes:
    """A grouped bar chart with a legend."""
    most = max(max(v) for _, v, _ in series) or 1
    left, bottom, top = 60, height - 40, 60
    plot_w = width - left - 20
    group = plot_w / len(labels)
    bar = (group - 16) / len(series)
    parts = [f'<svg xmlns="http://www.w3.org/2000/svg" width="{width}" height="{height}" viewBox="0 0 {width} {height}" font-family="Helvetica, Arial, sans-serif">',
             f'<title>{title}</title>', '<rect width="100%" height="100%" fill="#ffffff"/>',
             f'<text x="{left}" y="28" font-size="16" font-weight="bold" fill="#222">{title}</text>']
    for k in range(5):
        v = most * k / 4
        y = bottom - (bottom - top) * k / 4
        parts.append(f'<line x1="{left}" x2="{width - 20}" y1="{y}" y2="{y}" stroke="#e5e5ea"/>')
        parts.append(f'<text x="{left - 8}" y="{y + 4}" font-size="11" text-anchor="end" fill="#666">{unit}{v:,.0f}</text>')
    for i, label in enumerate(labels):
        x0 = left + i * group + 8
        for j, (_, values, color) in enumerate(series):
            h = (bottom - top) * values[i] / most
            parts.append(f'<rect x="{x0 + j * bar:.1f}" y="{bottom - h:.1f}" width="{bar - 3:.1f}" height="{h:.1f}" rx="2" fill="{color}"/>')
        parts.append(f'<text x="{x0 + (group - 16) / 2:.1f}" y="{bottom + 18}" font-size="11" text-anchor="middle" fill="#444">{label}</text>')
    lx = width - 20
    for name, _, color in reversed(series):
        lx -= 10 + len(name) * 7 + 16
        parts.append(f'<rect x="{lx}" y="18" width="12" height="12" rx="2" fill="{color}"/><text x="{lx + 16}" y="28" font-size="12" fill="#333">{name}</text>')
    parts.append("</svg>")
    return "\n".join(parts).encode()


def svg_logo(name: str, tagline: str, color: str = "#2f5d50") -> bytes:
    return f"""<svg xmlns="http://www.w3.org/2000/svg" width="480" height="160" viewBox="0 0 480 160" font-family="Georgia, serif">
<title>{name}</title>
<rect width="480" height="160" rx="16" fill="#f6f1e7"/>
<g transform="translate(36 30)" fill="none" stroke="{color}" stroke-width="7" stroke-linecap="round" stroke-linejoin="round">
<circle cx="24" cy="70" r="24"/><circle cx="96" cy="70" r="24"/>
<path d="M24 70 L52 30 L84 30 L96 70 M52 30 L60 70 L84 30 M44 22 L62 22 M80 30 L76 16 L90 14"/>
</g>
<text x="168" y="82" font-size="34" font-weight="bold" fill="{color}">{name}</text>
<text x="170" y="112" font-size="16" fill="#7a6a50" letter-spacing="2">{tagline}</text>
</svg>""".encode()


# Media: JPEG, audio and video, encoded by ffmpeg into scripts/sample-media.

MINUET = [("D5", 1), ("G4", 0.5), ("A4", 0.5), ("B4", 0.5), ("C5", 0.5), ("D5", 1), ("G4", 1), ("G4", 1),
          ("E5", 1), ("C5", 0.5), ("D5", 0.5), ("E5", 0.5), ("F#5", 0.5), ("G5", 1), ("G4", 1), ("G4", 1),
          ("C5", 1), ("D5", 0.5), ("C5", 0.5), ("B4", 0.5), ("A4", 0.5), ("B4", 1), ("C5", 0.5), ("B4", 0.5),
          ("A4", 0.5), ("G4", 0.5), ("F#4", 1), ("G4", 0.5), ("A4", 0.5), ("B4", 0.5), ("G4", 0.5), ("A4", 2), (None, 1)]

JINGLE = [("C5", 0.5), ("E5", 0.5), ("G5", 0.5), ("C6", 1), (None, 0.5), ("A5", 0.5), ("G5", 0.5), ("E5", 0.5), ("G5", 1.5),
          (None, 0.5), ("F5", 0.5), ("E5", 0.5), ("D5", 0.5), ("G5", 0.5), ("C5", 2), (None, 1),
          ("C5", 0.5), ("E5", 0.5), ("G5", 0.5), ("C6", 1), ("B5", 0.5), ("C6", 2), (None, 1)]


def _ffmpeg(args: list[str], stdin: bytes) -> None:
    subprocess.run(["ffmpeg", "-v", "error", "-y", *args], input=stdin, check=True)


def _frames_to(path: Path, frames, size: tuple[int, int], fps: int, codec: list[str]) -> None:
    raw = b"".join(f.rgb() for f in frames)
    _ffmpeg(["-f", "rawvideo", "-pix_fmt", "rgb24", "-s", f"{size[0]}x{size[1]}", "-r", str(fps), "-i", "-",
             *codec, "-map_metadata", "-1", "-fflags", "+bitexact", "-flags:v", "+bitexact", str(path)], raw)


def _jpeg(path: Path, c: Canvas) -> None:
    _ffmpeg(["-f", "rawvideo", "-pix_fmt", "rgb24", "-s", f"{c.width}x{c.height}", "-i", "-",
             "-frames:v", "1", "-q:v", "3", "-pix_fmt", "yuvj420p", "-fflags", "+bitexact", "-flags:v", "+bitexact", str(path)], c.rgb())


def make_media() -> None:
    """Draws the JPEGs, audio and video and has ffmpeg encode them into scripts/sample-media."""
    if not shutil.which("ffmpeg"):
        raise SystemExit("--make-media needs ffmpeg")
    MEDIA.mkdir(exist_ok=True)
    _jpeg(MEDIA / "kitchen-before.jpg", kitchen(False))
    _jpeg(MEDIA / "kitchen-after.jpg", kitchen(True))
    _jpeg(MEDIA / "storefront.jpg", storefront())
    audio = ["-ac", "1", "-map_metadata", "-1", "-fflags", "+bitexact", "-flags:a", "+bitexact"]
    _ffmpeg(["-f", "wav", "-i", "-", "-c:a", "libopus", "-b:a", "48k", *audio, str(MEDIA / "minuet.ogg")], melody_wav(MINUET, tempo=96))
    _ffmpeg(["-f", "wav", "-i", "-", "-c:a", "libmp3lame", "-b:a", "96k", *audio, str(MEDIA / "jingle.mp3")], melody_wav(JINGLE, tempo=132))
    _frames_to(MEDIA / "route.mp4", [route_map(i / 59, 480, 320) for i in range(60)], (480, 320), 12,
               ["-c:v", "libx264", "-pix_fmt", "yuv420p", "-crf", "30", "-preset", "slow", "-movflags", "+faststart"])
    _frames_to(MEDIA / "wheel.webm", [wheel_frame(i * math.pi / 40) for i in range(80)], (320, 240), 20,
               ["-c:v", "libvpx-vp9", "-pix_fmt", "yuv420p", "-b:v", "0", "-crf", "40", "-row-mt", "0", "-threads", "1"])
    for f in sorted(MEDIA.iterdir()):
        print(f"{f.name}: {f.stat().st_size} bytes")


def media(name: str) -> bytes:
    """A file --make-media made, as kept in the repository."""
    return (MEDIA / name).read_bytes()
