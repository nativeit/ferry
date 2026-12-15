"""Regenerates every Ferry logo, icon and PNG export from code.

Wordmark glyphs are Orbit Regular (SIL OFL 1.1, github.com/JAMO-TYPEFACE/Orbit),
converted to outlines so the SVGs need no font installed. Letters are tightened
(FERRY_TRACKING) and given a thin same-colour stroke (FERRY_EMBOLDEN) so the
wordmark balances the solid mark; set FERRY_EMBOLDEN=0 for the plain weight.
"""
import os, sys
from fontTools.ttLib import TTFont
from fontTools.pens.svgPathPen import SVGPathPen
from fontTools.pens.transformPen import TransformPen
from fontTools.pens.boundsPen import BoundsPen

# Usage: python3 build_assets.py <Orbit-Regular.ttf> <out-dir>
# Needs: pip install fonttools cairosvg pillow
FONT, OUT = sys.argv[1], sys.argv[2]
SVG_DIR = os.path.join(OUT, "svg")
os.makedirs(SVG_DIR, exist_ok=True)

C = dict(
    teal="#0F766E", teal_light="#2DD4BF", orange="#F97316", orange_deep="#C2410C",
    night="#0B1F2A", sail="#F5F1E8",
)

# ---------- wordmark glyph outlines ----------
from fontTools.varLib import instancer
font = TTFont(FONT)
if 'fvar' in font: font = instancer.instantiateVariableFont(font, {'wght': 800})
gs = font.getGlyphSet(); cmap = font.getBestCmap(); hmtx = font['hmtx']

def text_path(text, tracking=10):
    pen = SVGPathPen(gs, ntos=lambda v: ("%.1f" % v).rstrip("0").rstrip(".")); x = 0
    bp = BoundsPen(gs)
    for ch in text:
        g = cmap[ord(ch)]
        # flip y: font units y-up -> svg y-down, baseline at 0
        gs[g].draw(TransformPen(pen, (1, 0, 0, -1, x, 0)))
        gs[g].draw(TransformPen(bp, (1, 0, 0, -1, x, 0)))
        x += hmtx[g][0] + tracking
    return pen.getCommands(), bp.bounds, x - tracking

# Wordmark tuning: letter spacing and extra stroke weight, both in font units.
TRACKING = int(os.environ.get("FERRY_TRACKING", "-60"))
EMBOLDEN = float(os.environ.get("FERRY_EMBOLDEN", "40"))
word_d, word_b, word_adv = text_path("ferry", TRACKING)
STROKE = (f' stroke="{{c}}" stroke-width="{EMBOLDEN}" stroke-linejoin="miter"' if EMBOLDEN else "")

# ---------- mark geometry (64x64 grid) ----------
# Bookmark-ribbon sail above a simple hull, riding a small wave.
SAIL = "M23 10.5 h18 a2.5 2.5 0 0 1 2.5 2.5 v25 l-11.5 -7 l-11.5 7 v-25 a2.5 2.5 0 0 1 2.5 -2.5 z"
HULL = "M11 41.5 h42 a1.5 1.5 0 0 1 1.3 2.2 l-4.6 7.6 a3 3 0 0 1 -2.6 1.5 h-30.2 a3 3 0 0 1 -2.6 -1.5 l-4.6 -7.6 a1.5 1.5 0 0 1 1.3 -2.2 z"
WAVE = "M9 58 q5.5 -4 11 0 t11 0 t11 0 t11 0"

def mark_group(sail, hull, wave=None, wave_w=3):
    s = f'<path d="{SAIL}" fill="{sail}"/><path d="{HULL}" fill="{hull}"/>'
    if wave:
        s += f'<path d="{WAVE}" fill="none" stroke="{wave}" stroke-width="{wave_w}" stroke-linecap="round"/>'
    return s

def svg(w, h, body, vb=None, title="Ferry"):
    vb = vb or f"0 0 {w} {h}"
    return (f'<svg xmlns="http://www.w3.org/2000/svg" width="{w}" height="{h}" viewBox="{vb}" role="img" aria-label="{title}">'
            f'<title>{title}</title>{body}</svg>\n')

def write(name, content):
    with open(os.path.join(SVG_DIR, name), "w") as fh: fh.write(content)

# App icon: rounded square, teal field, sailcloth hull, orange bookmark sail.
ICON_BODY = (f'<rect width="64" height="64" rx="14" fill="{C["teal"]}"/>'
             + mark_group(C["orange"], C["sail"], C["teal_light"], 3))
write("ferry-icon.svg", svg(64, 64, ICON_BODY, title="Ferry icon"))

# Favicon / small icon: no wave, bigger shapes (cropped viewBox), still teal tile.
FAV_BODY = (f'<rect x="6" y="5" width="52" height="52" rx="11" fill="{C["teal"]}"/>'
            + mark_group(C["orange"], C["sail"]))
write("ferry-favicon.svg", svg(64, 64, FAV_BODY, vb="6 5 52 52", title="Ferry"))

# Bare marks (no tile) for use beside the wordmark.
write("ferry-mark.svg", svg(64, 64, mark_group(C["orange"], C["teal"], C["teal"]), title="Ferry mark"))
write("ferry-mark-dark.svg", svg(64, 64, mark_group(C["orange"], C["sail"], C["teal_light"]), title="Ferry mark"))
write("ferry-mark-mono.svg", svg(64, 64, mark_group("currentColor", "currentColor", "currentColor"), title="Ferry mark"))

# Tray/status icon states (monochrome, 16-friendly, no wave).
TRAY_SAIL_OUTLINE = f'<path d="{SAIL}" fill="none" stroke="currentColor" stroke-width="4" stroke-linejoin="round"/>'
TRAY_HULL = f'<path d="{HULL}" fill="currentColor"/>'
write("tray-idle.svg", svg(64, 64, TRAY_SAIL_OUTLINE + TRAY_HULL, vb="6 5 52 52", title="Ferry idle"))
write("tray-pending.svg", svg(64, 64, f'<path d="{SAIL}" fill="currentColor"/>' + TRAY_HULL, vb="6 5 52 52", title="Ferry changes pending"))
write("tray-error.svg", svg(64, 64, TRAY_SAIL_OUTLINE + TRAY_HULL + f'<circle cx="50" cy="14" r="7" fill="{C["orange"]}" stroke="{C["night"]}" stroke-width="2"/>'.replace(C["orange"], "#DC2626"), vb="6 5 52 52", title="Ferry error"))

# ---------- horizontal logo: mark + wordmark ----------
# Wordmark scaled so x-height ~ hull-to-sail span. Units: logo is 64 tall.
xmin, ymin, xmax, ymax = word_b
scale = 40 / (-ymin)                # ascender of f -> 40px
wx = 68                              # gap after mark
wy = 52.6                            # baseline on hull bottom
word_w = (xmax - xmin) * scale
W = int(wx + word_w + 4)

def logo(text_fill, mark_body):
    return (mark_body +
            f'<g transform="translate({wx - xmin*scale:.2f} {wy:.2f}) scale({scale:.5f})" fill="{text_fill}"' + STROKE.format(c=text_fill) + '>'
            f'<path d="{word_d}"/></g>')

write("ferry-logo.svg", svg(W, 64, logo(C["night"], mark_group(C["orange"], C["teal"], C["teal"])), title="Ferry"))
write("ferry-logo-dark.svg", svg(W, 64, logo(C["sail"], mark_group(C["orange"], C["sail"], C["teal_light"])), title="Ferry"))
write("ferry-logo-mono.svg", svg(W, 64, logo("currentColor", mark_group("currentColor", "currentColor", "currentColor")), title="Ferry"))
write("ferry-wordmark.svg", svg(int(word_w)+2, 64,
      f'<g transform="translate({1 - xmin*scale:.2f} {wy:.2f}) scale({scale:.5f})" fill="{C["night"]}"' + STROKE.format(c=C["night"]) + f'><path d="{word_d}"/></g>', title="Ferry"))

# Pixel-snapped 16x16 favicon (used for the 16px PNG and the .ico 16 layer).
write("ferry-favicon-16.svg", svg(16, 16,
    f'<rect width="16" height="16" rx="3.5" fill="{C["teal"]}"/>'
    f'<path d="M5 2 h6 v8 l-3 -2 l-3 2 z" fill="{C["orange"]}"/>'
    f'<path d="M2 11 h12 l-2 3 h-8 z" fill="{C["sail"]}"/>', title="Ferry"))

# ---------- PNG / ICO exports ----------
import cairosvg
from PIL import Image
o=OUT; png=f"{o}/png"; os.makedirs(png,exist_ok=True)
def r(svg,w,out,h=None):
    cairosvg.svg2png(url=f"{o}/svg/{svg}",write_to=f"{png}/{out}",output_width=w,output_height=h)
for s in (48,64,128,256,512,1024): r("ferry-icon.svg",s,f"ferry-icon-{s}.png")
r("ferry-favicon-16.svg",16,"favicon-16.png")
for s in (24,32): r("ferry-favicon.svg",s,f"favicon-{s}.png")
r("ferry-icon.svg",180,"apple-touch-icon.png")
for s in (192,512): r("ferry-icon.svg",s,f"android-chrome-{s}.png")
for n in ("ferry-logo","ferry-logo-dark"):
    r(f"{n}.svg",404,f"{n}.png"); r(f"{n}.svg",808,f"{n}@2x.png")


a=[Image.open(f"{png}/{n}").convert("RGBA") for n in ("ferry-icon-48.png","favicon-32.png","favicon-16.png")]
a[0].save(f"{o}/favicon.ico",format="ICO",sizes=[(16,16),(32,32),(48,48)],append_images=a[1:])
