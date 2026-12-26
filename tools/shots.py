#!/usr/bin/env python3
"""Regenerates the README screenshots from what the dashboard really draws.

    python3 tools/shots.py

Needs Go, Google Chrome and ffmpeg. Only uses the made-up data of --demo.
"""
import html, os, re, subprocess, sys, tempfile
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
OUT = ROOT / "assets"
CHROME = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
CW, CH = 9, 19  # cell size in px
THEMES = {"dark": ("#14121f", "#e5e7eb", "#3f4657")}
SGR = re.compile(r"\x1b\[([\d;:]*)m|\x1b\][^\a\x1b]*(?:\a|\x1b\\)|\x1b\[[\d;?]*[A-Za-z]")
BASIC = ["#1f2330", "#f87171", "#4ade80", "#fbbf24", "#60a5fa", "#a78bfa", "#22d3ee", "#e5e7eb"]


def spans(text):
    """ANSI text -> HTML, with every non-ASCII character pinned to its cell."""
    fg = bg = None
    bold = dim = False
    out = []
    pos = 0

    def put(s):
        if not s:
            return
        css = "".join([f"color:{fg};" if fg else "", f"background:{bg};" if bg else "",
                       "font-weight:700;" if bold else "", "opacity:.62;" if dim else ""])
        body = "".join(html.escape(c) if ord(c) < 127 or c == "\n" else f"<i>{c}</i>" for c in s)
        out.append(f'<span style="{css}">{body}</span>' if css else body)

    for m in SGR.finditer(text):
        put(text[pos:m.start()])
        pos = m.end()
        if m.group(1) is None:
            continue
        p = [int(x or 0) for x in re.split("[;:]", m.group(1))]
        i = 0
        while i < len(p):
            c = p[i]
            if c == 0:
                fg = bg = None
                bold = dim = False
            elif c == 1:
                bold = True
            elif c == 2:
                dim = True
            elif c in (38, 48) and p[i + 1:i + 2] == [2]:
                color = "#%02x%02x%02x" % tuple(p[i + 2:i + 5])
                if c == 38:
                    fg = color
                else:
                    bg = color
                i += 4
            elif 30 <= c <= 37:
                fg = BASIC[c - 30]
            i += 1
    put(text[pos:])
    return "".join(out)


def page(text, theme, title):
    back, ink, edge = THEMES[theme]
    lines = text.split("\n")
    cols = max(len(SGR.sub("", l)) for l in lines)
    w, h = cols * CW + 36, len(lines) * CH + 36 + 34
    return f"""<!doctype html><meta charset=utf-8><style>
*{{margin:0;box-sizing:border-box}} body{{background:transparent;width:{w}px;height:{h}px}}
.win{{width:{w}px;height:{h}px;background:{back};border:1px solid {edge};border-radius:12px;overflow:hidden}}
.bar{{height:34px;display:flex;align-items:center;gap:8px;padding:0 14px;font:12px -apple-system,Helvetica;color:{edge}}}
.bar b{{width:12px;height:12px;border-radius:50%}} .bar span{{flex:1;text-align:center;margin-right:52px;color:{ink};opacity:.55}}
pre{{padding:8px 18px;font:15px/{CH}px Menlo;color:{ink};white-space:pre}} pre,pre *{{letter-spacing:0}}
pre{{font-size:{CW / 0.60205:.4f}px}} i{{display:inline-block;width:{CW}px;height:{CH}px;vertical-align:top;font-style:normal;overflow:visible;white-space:nowrap}}
</style><div class=win><div class=bar><b style="background:#ff5f57"></b><b style="background:#febc2e"></b><b style="background:#28c840"></b><span>{title}</span></div><pre>{spans(text)}</pre></div>""", w, h


def shoot(src, dst, theme, title="macupdate-tui --demo", scale=2):
    doc, w, h = page(Path(src).read_text(), theme, title)
    with tempfile.TemporaryDirectory() as tmp:
        f = Path(tmp) / "p.html"
        f.write_text(doc)
        subprocess.run([CHROME, "--headless=new", "--disable-gpu", "--hide-scrollbars", f"--user-data-dir={tmp}/c",
                        "--default-background-color=00000000", f"--force-device-scale-factor={scale}",
                        f"--window-size={w},{h}", f"--screenshot={dst}", f.as_uri()],
                       check=True, capture_output=True, timeout=60)


def main():
    OUT.mkdir(exist_ok=True)
    if len(sys.argv) == 3:  # shots.py console.ans console.png
        return shoot(sys.argv[1], Path(sys.argv[2]).resolve(), "dark", "macupdate")
    for lang, suffix in (("en", ""), ("es", "-es")):
        render(lang, suffix)


def render(lang, suffix):
    with tempfile.TemporaryDirectory() as tmp:
        subprocess.run(["go", "test", "-count=1", "-run", "^TestShots$", "."], cwd=ROOT, check=True,
                       env={**os.environ, "SHOTS": tmp, "SHOTS_LANG": lang})
        files = sorted(Path(tmp).glob("*.ans"))
        jobs = []
        for f in files:
            if f.stem.startswith("frame"):
                jobs.append((f, f.with_suffix(".png"), "dark", "macupdate-tui --demo", 1))
            else:
                jobs.append((f, OUT / (f.stem + suffix + ".png"), "dark"))
        with ThreadPoolExecutor(6) as pool:
            list(pool.map(lambda j: shoot(*j), jobs))
        subprocess.run(["ffmpeg", "-y", "-loglevel", "error", "-framerate", "8", "-i", f"{tmp}/frame-%03d.png", "-vf",
                        "split[a][b];[a]palettegen=max_colors=160:stats_mode=diff[p];[b][p]paletteuse=dither=none:diff_mode=rectangle",
                        str(OUT / f"demo{suffix}.gif")], check=True)


if __name__ == "__main__":
    main()
