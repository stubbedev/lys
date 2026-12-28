"""Fills the made-up home of the person in the manual's pictures."""

import math
import pathlib
import random
import sys
from email.message import EmailMessage
from email.utils import format_datetime
from datetime import datetime, timedelta, timezone

from PIL import Image, ImageChops, ImageDraw, ImageFilter

HOME = pathlib.Path.home()
MAIL = pathlib.Path(sys.argv[1])


def blend(a, b, t):
    return tuple(round(x + (y - x) * t) for x, y in zip(a, b))


def landscape(path, size, sky, far, near, sun, seed):
    rng = random.Random(seed)
    w, h = size
    img = Image.new("RGB", size)
    draw = ImageDraw.Draw(img)
    for y in range(h):
        t = y / h
        draw.line([(0, y), (w, y)], fill=blend(sky[0], sky[1], min(1, t * 1.7)))
    glow = Image.new("RGB", size)
    x, y, r = w * sun[0], h * sun[1], h * 0.055
    ImageDraw.Draw(glow).ellipse([x - 4 * r, y - 4 * r, x + 4 * r, y + 4 * r], fill=(90, 70, 60))
    glow = glow.filter(ImageFilter.GaussianBlur(h * 0.11))
    img = ImageChops.add(img, glow)
    draw = ImageDraw.Draw(img)
    draw.ellipse([x - r, y - r, x + r, y + r], fill=sun[2])
    ridges = 6
    for i in range(ridges):
        t = i / (ridges - 1)
        base = h * (0.52 + 0.42 * t)
        height = h * (0.17 - 0.09 * t)
        waves = [(rng.uniform(0.6, 2.2) * (k + 1), rng.uniform(0, 7), 1 / (k + 1) ** 1.25) for k in range(7)]
        points = [
            (px, base - height * sum(a * math.sin(f * px / w * math.tau + p) for f, p, a in waves) / 1.7)
            for px in range(0, w + 4, 4)
        ]
        draw.polygon([*points, (w, h), (0, h)], fill=blend(far, near, t))
    path.parent.mkdir(parents=True, exist_ok=True)
    img.save(path, quality=92)


SCENES = {
    "Dusk over the ridge": (((38, 30, 72), (226, 128, 104)), (122, 82, 122), (22, 18, 38), (0.68, 0.40, (255, 222, 180)), 4),
    "Morning fog": (((120, 160, 196), (240, 226, 204)), (166, 186, 198), (44, 74, 84), (0.30, 0.33, (255, 250, 232)), 9),
    "North wind": (((14, 28, 58), (72, 150, 170)), (48, 96, 122), (8, 18, 34), (0.78, 0.22, (232, 244, 250)), 15),
    "Late summer": (((86, 132, 180), (250, 204, 140)), (176, 144, 120), (56, 52, 44), (0.52, 0.42, (255, 240, 200)), 22),
    "Pine valley": (((150, 190, 200), (226, 236, 220)), (120, 160, 148), (18, 52, 46), (0.22, 0.26, (255, 255, 244)), 31),
    "Red hills": (((60, 24, 44), (240, 150, 90)), (170, 78, 70), (44, 16, 28), (0.40, 0.44, (255, 214, 150)), 40),
}


def write(path, text):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text)


landscape(HOME / "Pictures/Wallpapers/ridge.png", (2880, 1800), *SCENES["Dusk over the ridge"])
for name, scene in SCENES.items():
    landscape(HOME / f"Pictures/Hiking/{name}.jpg", (1600, 1067), *scene)

write(HOME / "Documents/Trip plan.md", """# Three days on the ridge

A long weekend in the hills, **two nights** in huts and one summit.

## Day by day

| Day | Route | Distance | Ascent |
| --- | --- | ---: | ---: |
| Friday | Station to Birch Hut | 11 km | 620 m |
| Saturday | Birch Hut to North Hut | 17 km | 980 m |
| Sunday | North Hut to the valley | 14 km | 310 m |

## To pack

- [x] Rain jacket
- [x] Map and compass
- [ ] Stove and gas
- [ ] Head torch

> Check the forecast on Thursday evening. Above 1,200 m the path is closed
> when the wind passes 20 m/s.
""")
write(HOME / "Documents/Budget.csv", "Item,Cost\nTrain,48\nHuts,120\nFood,65\n")
write(HOME / "Documents/Letter to the landlord.txt", "Dear Mr Holm,\n\nThe window in the kitchen no longer closes.\n")
write(HOME / "Music/Setlist.txt", "Evening Walk\nHarbour Lights\n")
write(HOME / "Downloads/checksums.txt", "ok\n")
write(HOME / "Projects/weather/main.go", '''package main

import (
	"fmt"
	"os"
)

type reading struct {
	Station string
	Celsius float64
}

func warmest(all []reading) (reading, bool) {
	if len(all) == 0 {
		return reading{}, false
	}
	top := all[0]
	for _, r := range all[1:] {
		if r.Celsius > top.Celsius {
			top = r
		}
	}
	return top, true
}

func main() {
	top, ok := warmest([]reading{
		{"Harbour", 11.5},
		{"Ridge", 4.2},
		{"Valley", 13.8},
	})
	if !ok {
		fmt.Fprintln(os.Stderr, "no readings")
		os.Exit(1)
	}
	fmt.Printf("%s: %.1f degrees\\n", top.Station, top.Celsius)
}
''')
write(HOME / "Projects/weather/README.md", "# weather\n\nPrints the warmest station.\n")
write(HOME / "Projects/weather/.git/HEAD", "ref: refs/heads/main\n")

NOW = datetime.now(timezone.utc)


def mail(folder, n, sender, subject, text, hours, seen=True, html=None, picture=None):
    m = EmailMessage()
    m["From"] = sender
    m["To"] = "Sam Rivers <sam@example.org>"
    m["Subject"] = subject
    m["Date"] = format_datetime(NOW - timedelta(hours=hours))
    m["Message-ID"] = f"<{folder.lower()}-{n}@example.org>"
    m.set_content(text)
    if html:
        m.add_alternative(html, subtype="html")
        if picture:
            m.get_payload()[1].add_related(picture.read_bytes(), "image", "jpeg", cid="<picture>")
    write_to = MAIL / folder / f"{1000 - hours:04}{'S' if seen else 'N'}.eml"
    write_to.parent.mkdir(parents=True, exist_ok=True)
    write_to.write_bytes(m.as_bytes())


hero = HOME / ".cache/mail.jpg"
hero.parent.mkdir(exist_ok=True)
Image.open(HOME / "Pictures/Hiking/Morning fog.jpg").resize((560, 373)).crop((0, 60, 560, 300)).save(hero, quality=88)

mail("INBOX", 1, "Birch Hut <booking@hut.example>", "Your beds are booked for Friday", "Two beds, Friday to Saturday.", 1, False,
     """<html><body style="margin:0;font-family:sans-serif"><div style="max-width:560px">
<img src="cid:picture" width="560" height="240" alt="Fog over the valley"><h2>See you on Friday, Sam</h2>
<p>Two beds in the east room are yours from <b>Friday</b> to <b>Saturday</b>. The stove is lit from four in the afternoon, and supper is at seven.</p>
<table cellpadding="8" style="border-collapse:collapse"><tr><td>Arrival</td><td><b>Friday, from 16:00</b></td></tr>
<tr><td>Beds</td><td><b>2, east room</b></td></tr><tr><td>Supper</td><td><b>19:00, vegetable stew</b></td></tr></table>
<p>Bring a sheet or a sleeping bag. The path from the station is marked in red.</p>
<p><a href="https://hut.example/booking" style="background:#2f6f62;color:#ffffff;padding:10px 18px;text-decoration:none">Change the booking</a></p>
</div></body></html>""", hero)
mail("INBOX", 2, "Noor Haddad <noor@example.org>", "Train on Friday?", "The 13:12 leaves from platform 4. Shall I get the tickets?\n\nNoor\n", 2, False)
mail("INBOX", 3, "Eli Park <eli@example.org>", "Photos from last time", "I finally sorted them. The one from the ridge is my favourite.\n", 5)
mail("INBOX", 4, "City Library <loans@library.example>", "Two books are due on Monday", "The Living Mountain\nA Field Guide to Clouds\n", 9)
mail("INBOX", 5, "Mina Olsen <mina@example.org>", "Re: Review of the station map", "Looks right to me now. I only moved the label of the harbour.\n", 20)
mail("INBOX", 6, "Weather Club <news@weather.example>", "The clouds of December", "This month: how fog forms in a valley.\n", 30)
mail("INBOX", 7, "Noor Haddad <noor@example.org>", "Packing list", "I have the stove. Can you take the map?\n", 47)
mail("INBOX", 8, "Harbour Cinema <tickets@cinema.example>", "Your seats for Thursday", "Row F, seats 7 and 8.\n", 70)
mail("Archive", 1, "Eli Park <eli@example.org>", "Lunch", "Tuesday works.\n", 200)
mail("Sent", 1, "Sam Rivers <sam@example.org>", "Re: Packing list", "Yes.\n", 46)
for empty in ("Drafts", "Trash"):
    (MAIL / empty).mkdir(parents=True, exist_ok=True)
