import cairosvg, io, sys
from PIL import Image, ImageDraw, ImageFont
D=sys.argv[1]
FONT=sys.argv[2] if len(sys.argv)>2 else 'Nunito[wght].ttf'
F=lambda s,w=700: ImageFont.truetype(FONT, s) 
def font(s,w):
    f=ImageFont.truetype(FONT, s); f.set_variation_by_axes([w]); return f
def svg(name,w,color=None):
    s=open(f"{D}/svg/{name}").read()
    if color: s=s.replace('currentColor',color)
    return Image.open(io.BytesIO(cairosvg.svg2png(bytestring=s.encode(),output_width=w))).convert("RGBA")
W,H=1600,1000
im=Image.new("RGBA",(W,H),"#F5F1E8"); d=ImageDraw.Draw(im)
d.rectangle([800,0,W,560],fill="#0B1F2A")
im.alpha_composite(svg("ferry-logo.svg",560),(80,60))
im.alpha_composite(svg("ferry-logo-dark.svg",560),(880,60))
im.alpha_composite(svg("ferry-icon.svg",200),(80,300))
x=320
for s in (96,48,32,16):
    n="ferry-favicon-16.svg" if s==16 else "ferry-favicon.svg"
    im.alpha_composite(svg(n,s),(x,400-s//2)); x+=s+30
x=880
for n in ("tray-idle.svg","tray-pending.svg","tray-error.svg"):
    im.alpha_composite(svg(n,48,"#F5F1E8"),(x,300)); im.alpha_composite(svg(n,16,"#F5F1E8"),(x+16,370)); x+=110
lab=font(18,600); sm=font(15,500)
d.text((880,410),"tray: idle · pending · error",font=lab,fill="#9DB2BA")
d.text((80,520),"app icon · favicon 96/48/32/16",font=lab,fill="#4A5D66")
sw=[("Harbor Teal","#0F766E","#FFFFFF"),("Harbor Teal Light","#2DD4BF","#0B1F2A"),("Buoy Orange","#F97316","#0B1F2A"),
    ("Night Water","#0B1F2A","#F5F1E8"),("Sailcloth","#F5F1E8","#0B1F2A"),("Orange text","#C2410C","#FFFFFF"),
    ("Success","#137333","#FFFFFF"),("Danger","#B91C1C","#FFFFFF")]
x,y=80,620
for name,hexv,fg in sw:
    d.rounded_rectangle([x,y,x+170,y+150],radius=14,fill=hexv,outline="#D8D0BE" if hexv=="#F5F1E8" else None,width=2)
    d.text((x+14,y+92),name,font=lab,fill=fg); d.text((x+14,y+118),hexv,font=sm,fill=fg); x+=180
d.text((80,820),"Wordmark: Nunito ExtraBold (outlined) · UI: system-ui · Mono: JetBrains Mono / system monospace",font=lab,fill="#4A5D66")
d.text((80,860),"Your browsers, on the same page.",font=font(34,800),fill="#0F766E")
im.convert("RGB").save(f"{D}/ferry-brand-sheet.png")
