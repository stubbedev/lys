"""Writes pictures as WebP into a directory, under their own names."""

import pathlib
import sys

from PIL import Image

out = pathlib.Path(sys.argv[1])
for name in sys.argv[2:]:
    Image.open(name).convert("RGB").save(out / f"{pathlib.Path(name).stem}.webp", quality=90)
