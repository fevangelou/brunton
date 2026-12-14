#!/usr/bin/env python3
"""Makes a font whose block and line characters fill IBM Plex Mono's cell, like
terminals draw them.  tests/block-font.py out.ttf   (needs fonttools)"""
import sys
from fontTools.fontBuilder import FontBuilder
from fontTools.pens.ttGlyphPen import TTGlyphPen

W, TOP, BOTTOM = 600, 1025, -275
MID, T = (TOP + BOTTOM) // 2, 90  # middle of the cell, half a thick line
L, R = W // 2 - T, W // 2 + T
over = 6  # a hair of overlap hides rounding seams
SHAPES = {
    "█": [(0, BOTTOM, W, TOP)], "▀": [(0, MID, W, TOP)], "▄": [(0, BOTTOM, W, MID)], "▌": [(0, BOTTOM, W // 2, TOP)],
    "━": [(0, MID - T, W, MID + T)], "┃": [(L, BOTTOM, R, TOP)],
    "┏": [(L, BOTTOM, R, MID + T), (L, MID - T, W, MID + T)], "┓": [(L, BOTTOM, R, MID + T), (0, MID - T, R, MID + T)],
    "┗": [(L, MID - T, R, TOP), (L, MID - T, W, MID + T)], "┛": [(L, MID - T, R, TOP), (0, MID - T, R, MID + T)],
}
glyphs, cmap = {".notdef": TTGlyphPen(None).glyph()}, {}
for ch, boxes in SHAPES.items():
    pen = TTGlyphPen(None)
    for x0, y0, x1, y1 in boxes:
        y0, y1 = (y0 - over if y0 == BOTTOM else y0), (y1 + over if y1 == TOP else y1)
        x0, x1 = (x0 - over if x0 == 0 else x0), (x1 + over if x1 == W else x1)
        pen.moveTo((x0, y0)); pen.lineTo((x0, y1)); pen.lineTo((x1, y1)); pen.lineTo((x1, y0)); pen.closePath()
    name = f"uni{ord(ch):04X}"
    glyphs[name], cmap[ord(ch)] = pen.glyph(), name
fb = FontBuilder(1000, isTTF=True)
fb.setupGlyphOrder(list(glyphs))
fb.setupCharacterMap(cmap)
fb.setupGlyf(glyphs)
fb.setupHorizontalMetrics({g: (W, 0) for g in glyphs})
fb.setupHorizontalHeader(ascent=TOP, descent=BOTTOM)
fb.setupNameTable({"familyName": "Brunton Blocks", "styleName": "Regular"})
fb.setupOS2(sTypoAscender=TOP, sTypoDescender=BOTTOM, usWinAscent=TOP, usWinDescent=-BOTTOM)
fb.setupPost()
fb.save(sys.argv[1])
