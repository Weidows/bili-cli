#!/usr/bin/env python3
"""Generate the bili-cli app icon (PNG + multi-size ICO).

The mark is a Bilibili-pink/blue rounded tile, a terminal/TV screen with
antennae, and a `>_` prompt. Everything is drawn at 4x and downsampled so the
small 16/32 px taskbar sizes stay clean.

Run from anywhere: python -I assets/make-icon.py
"""

from pathlib import Path

from PIL import Image, ImageDraw, ImageFilter

S = 4  # supersampling factor
SIZE = 1024
W = SIZE * S
OUT = Path(__file__).resolve().parent

PINK = (251, 114, 153)
PINK_LIGHT = (255, 143, 176)
BLUE = (0, 161, 214)
WHITE = (255, 255, 255)
SHADOW = (44, 32, 62)


def lerp(a, b, t):
    return tuple(round(x + (y - x) * t) for x, y in zip(a, b))


def pt(x, y):
    return (x * S, y * S)


def box(x1, y1, x2, y2):
    return (x1 * S, y1 * S, x2 * S, y2 * S)


def make_gradient() -> Image.Image:
    """A 1024 square diagonal gradient, then scaled to the working size."""
    small = Image.new("RGB", (256, 256))
    px = small.load()
    for y in range(256):
        for x in range(256):
            t = (x + y) / 510
            if t < 0.5:
                px[x, y] = lerp(PINK_LIGHT, PINK, t * 2)
            else:
                px[x, y] = lerp(PINK, BLUE, (t - 0.5) * 2)
    return small.resize((W, W), Image.Resampling.BICUBIC)


def round_line(draw: ImageDraw.ImageDraw, points, width: int, fill):
    """Pillow lines have butt caps; add circles so joints/caps are rounded."""
    draw.line(points, fill=fill, width=width, joint="curve")
    radius = width // 2
    for x, y in points:
        draw.ellipse((x - radius, y - radius, x + radius, y + radius), fill=fill)


def main() -> None:
    canvas = make_gradient()

    # Rounded tile mask, leaving a small transparent margin at the edges.
    margin = 52 * S
    radius = 720 * S
    mask = Image.new("L", (W, W), 0)
    ImageDraw.Draw(mask).rounded_rectangle(
        (margin, margin, W - margin, W - margin), radius=radius, fill=255
    )
    icon = Image.new("RGBA", (W, W), (0, 0, 0, 0))
    icon.paste(canvas, (0, 0), mask)

    # Antennae sit behind the screen, so their bases disappear into it.
    antennae = Image.new("RGBA", (W, W), (0, 0, 0, 0))
    ad = ImageDraw.Draw(antennae)
    for tip in (pt(330, 165), pt(742, 165)):
        round_line(ad, [pt(536, 372), tip], 52 * S, WHITE)
        ad.ellipse(
            (tip[0] - 32 * S, tip[1] - 32 * S, tip[0] + 32 * S, tip[1] + 32 * S),
            fill=WHITE,
        )
    icon.alpha_composite(antennae)

    # Soft shadow under the screen.
    shadow = Image.new("RGBA", (W, W), (0, 0, 0, 0))
    ImageDraw.Draw(shadow).rounded_rectangle(
        box(206, 356, 866, 866), radius=86 * S, fill=SHADOW + (80,)
    )
    shadow = shadow.filter(ImageFilter.GaussianBlur(46 * S))
    icon.alpha_composite(shadow)

    # The terminal/TV screen.
    d = ImageDraw.Draw(icon)
    d.rounded_rectangle(box(198, 318, 874, 848), radius=86 * S, fill=WHITE)

    # `>_` prompt in Bilibili colours.
    round_line(d, [pt(330, 470), pt(556, 588), pt(330, 706)], 66 * S, PINK)
    d.rounded_rectangle(box(626, 682, 802, 730), radius=24 * S, fill=BLUE)

    icon = icon.resize((SIZE, SIZE), Image.Resampling.LANCZOS)
    icon.save(OUT / "icon.png")
    icon.save(
        OUT / "icon.ico",
        sizes=[(16, 16), (20, 20), (24, 24), (32, 32), (40, 40), (48, 48), (64, 64), (128, 128), (256, 256)],
    )


if __name__ == "__main__":
    main()
