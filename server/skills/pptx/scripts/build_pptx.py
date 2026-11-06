#!/usr/bin/env python3
"""Build a 16:9 .pptx from a JSON slide spec (see ../SKILL.md).

usage: build_pptx.py deck.json out.pptx
"""
import json
import os
import sys

from lxml import etree
from pptx import Presentation
from pptx.dml.color import RGBColor
from pptx.enum.shapes import MSO_SHAPE
from pptx.enum.text import MSO_ANCHOR, PP_ALIGN
from pptx.oxml.ns import qn
from pptx.util import Emu, Pt

W, H = Emu(12192000), Emu(6858000)  # 13.333 x 7.5 in
THEMES = {
    "teal": "0F9E8F", "blue": "2563EB", "ink": "1D1D1F", "rose": "E11D48", "amber": "D97706",
}
INK, MUTED, FAINT, BG_SOFT, WHITE = "1D1D1F", "6E6E73", "D8D8DC", "F5F5F7", "FFFFFF"
LATIN, EA = "Arial", "Microsoft YaHei"  # Keynote/PowerPoint on macOS substitute PingFang for YaHei

warnings = []


def rgb(h):
    return RGBColor.from_string(h)


def inch(x):
    return Emu(int(x * 914400))


def set_font(run, size, color=INK, bold=False):
    f = run.font
    f.size, f.bold, f.name = Pt(size), bold, LATIN
    f.color.rgb = rgb(color)
    rpr = run._r.get_or_add_rPr()
    for tag in ("a:ea", "a:cs"):
        el = rpr.find(qn(tag))
        if el is None:
            el = etree.SubElement(rpr, qn(tag))
        el.set("typeface", EA)


def textbox(slide, x, y, w, h, text="", size=18, color=INK, bold=False, align=PP_ALIGN.LEFT, anchor=MSO_ANCHOR.TOP, spacing=1.15):
    tb = slide.shapes.add_textbox(inch(x), inch(y), inch(w), inch(h))
    tf = tb.text_frame
    tf.word_wrap = True
    tf.vertical_anchor = anchor
    tf.margin_left = tf.margin_right = inch(0.05)
    tf.margin_top = tf.margin_bottom = inch(0.03)
    lines = text.split("\n") if isinstance(text, str) else text
    for i, line in enumerate(lines):
        p = tf.paragraphs[0] if i == 0 else tf.add_paragraph()
        p.alignment = align
        p.line_spacing = spacing
        set_font(p.add_run(), size, color, bold)
        p.runs[0].text = line
    return tb


def rect(slide, x, y, w, h, fill, shape=MSO_SHAPE.RECTANGLE):
    s = slide.shapes.add_shape(shape, inch(x), inch(y), inch(w), inch(h))
    s.fill.solid()
    s.fill.fore_color.rgb = rgb(fill)
    s.line.fill.background()
    s.shadow.inherit = False
    return s


def vlen(s):
    return sum(2 if ord(c) > 0x2E80 else 1 for c in s)


class Deck:
    def __init__(self, spec, base):
        self.spec, self.base = spec, base
        self.accent = THEMES.get(spec.get("theme", "teal"), THEMES["teal"])
        self.footer = spec.get("footer", "")
        self.prs = Presentation()
        self.prs.slide_width, self.prs.slide_height = W, H
        self.blank = self.prs.slide_layouts[6]
        self.n = 0

    def new(self, bg=WHITE):
        s = self.prs.slides.add_slide(self.blank)
        s.background.fill.solid()
        s.background.fill.fore_color.rgb = rgb(bg)
        self.n += 1
        return s

    def chrome(self, s, title):
        """Title, accent rule and footer shared by content slides."""
        rect(s, 0.6, 0.55, 0.08, 0.62, self.accent)
        textbox(s, 0.85, 0.45, 11.8, 0.85, title, 28, INK, True, anchor=MSO_ANCHOR.MIDDLE)
        if vlen(title) > 44:
            warnings.append(f"第 {self.n} 页标题过长（建议 ≤ 22 个汉字）")
        if self.footer:
            textbox(s, 0.6, 7.0, 8, 0.3, self.footer, 10, MUTED)
        textbox(s, 11.9, 7.0, 0.85, 0.3, str(self.n), 10, MUTED, align=PP_ALIGN.RIGHT)

    def bullets_into(self, s, x, y, w, h, items, size=None):
        if size is None:  # fewer points, larger type, so short slides don't look empty
            size = 26 if len(items) <= 3 else 24 if len(items) <= 5 else 21
        if len(items) > 6:
            warnings.append(f"第 {self.n} 页要点 {len(items)} 条（建议 ≤ 6）")
        tb = s.shapes.add_textbox(inch(x), inch(y), inch(w), inch(h))
        tf = tb.text_frame
        tf.word_wrap = True
        for i, raw in enumerate(items):
            sub = raw.startswith("  ") or raw.startswith("\t")
            text = raw.strip().lstrip("-•*").strip()
            if vlen(text) > 80:
                warnings.append(f"第 {self.n} 页要点过长：{text[:16]}…")
            p = tf.paragraphs[0] if i == 0 else tf.add_paragraph()
            p.line_spacing = 1.25
            p.space_after = Pt(size * 0.7 if not sub else size * 0.35)
            p.level = 1 if sub else 0
            bullet = p.add_run()
            set_font(bullet, size - 2 if sub else size, self.accent if not sub else MUTED, True)
            bullet.text = ("–  " if sub else "●  ")
            if not sub:
                bullet.font.size = Pt(size * 0.55)
            r = p.add_run()
            set_font(r, size - 3 if sub else size, MUTED if sub else INK)
            r.text = text
            if sub:
                p.runs[0].text = "      –  "
        return tb

    # ---- layouts -------------------------------------------------------
    def cover(self, d):
        s = self.new(INK)
        rect(s, 0, 0, 0.35, 7.5, self.accent)
        textbox(s, 1.1, 2.2, 11, 1.6, d.get("title", ""), 44, WHITE, True, anchor=MSO_ANCHOR.BOTTOM)
        rect(s, 1.15, 4.0, 1.2, 0.06, self.accent)
        textbox(s, 1.1, 4.3, 11, 0.8, d.get("subtitle", ""), 22, "C7C7CC")
        textbox(s, 1.1, 6.3, 11, 0.5, d.get("meta", ""), 14, "8E8E93")
        return s

    def section(self, d):
        s = self.new(self.accent)
        textbox(s, 1.1, 2.6, 11, 1.4, d.get("title", ""), 40, WHITE, True, anchor=MSO_ANCHOR.BOTTOM)
        textbox(s, 1.1, 4.15, 11, 0.8, d.get("subtitle", ""), 20, "F2F2F2")
        return s

    def closing(self, d):
        s = self.new(INK)
        textbox(s, 0.5, 2.6, 12.3, 1.4, d.get("title", "谢谢"), 48, WHITE, True, align=PP_ALIGN.CENTER, anchor=MSO_ANCHOR.MIDDLE)
        rect(s, 6.07, 4.15, 1.2, 0.06, self.accent)
        textbox(s, 0.5, 4.4, 12.3, 0.8, d.get("subtitle", ""), 20, "C7C7CC", align=PP_ALIGN.CENTER)
        return s

    def agenda(self, d):
        s = self.new()
        self.chrome(s, d.get("title", "目录"))
        items = d.get("items", [])
        if len(items) > 7:
            warnings.append(f"第 {self.n} 页目录项过多（建议 ≤ 7）")
        top, step = 1.75, min(0.75, 4.9 / max(len(items), 1))
        for i, it in enumerate(items):
            y = top + i * step
            c = rect(s, 1.0, y, 0.55, 0.55, self.accent, MSO_SHAPE.OVAL)
            c.text_frame.text = ""
            textbox(s, 1.0, y, 0.55, 0.55, f"{i + 1:02d}", 14, WHITE, True, PP_ALIGN.CENTER, MSO_ANCHOR.MIDDLE)
            textbox(s, 1.8, y, 10, 0.55, it, 22, INK, anchor=MSO_ANCHOR.MIDDLE)
        return s

    def bullets(self, d):
        s = self.new()
        self.chrome(s, d.get("title", ""))
        self.bullets_into(s, 0.95, 1.75, 11.4, 5.0, d.get("bullets", []))
        return s

    def two_column(self, d):
        s = self.new()
        self.chrome(s, d.get("title", ""))
        for i, key in enumerate(("left", "right")):
            col = d.get(key, {})
            x = 0.75 + i * 6.05
            rect(s, x, 1.65, 5.8, 5.0, BG_SOFT, MSO_SHAPE.ROUNDED_RECTANGLE).adjustments[0] = 0.04
            rect(s, x, 1.65, 5.8, 0.08, self.accent)
            textbox(s, x + 0.35, 1.9, 5.1, 0.6, col.get("heading", ""), 22, INK, True)
            n = len(col.get("bullets", []))
            self.bullets_into(s, x + 0.35, 2.7, 5.1, 3.8, col.get("bullets", []), 21 if n <= 4 else 18)
        return s

    def stats(self, d):
        s = self.new()
        self.chrome(s, d.get("title", ""))
        items = d.get("items", [])[:4]
        if not 2 <= len(d.get("items", [])) <= 4:
            warnings.append(f"第 {self.n} 页数据卡片建议 2–4 个")
        n = max(len(items), 1)
        gap = 0.35
        w = (11.8 - gap * (n - 1)) / n
        for i, it in enumerate(items):
            x = 0.75 + i * (w + gap)
            card = rect(s, x, 2.2, w, 3.4, BG_SOFT, MSO_SHAPE.ROUNDED_RECTANGLE)
            card.adjustments[0] = 0.06
            value = str(it.get("value", ""))
            textbox(s, x + 0.2, 2.6, w - 0.4, 1.5, value, 54 if vlen(value) <= 6 else 40, self.accent, True, PP_ALIGN.CENTER, MSO_ANCHOR.MIDDLE)
            textbox(s, x + 0.25, 4.2, w - 0.5, 1.1, it.get("label", ""), 17, MUTED, align=PP_ALIGN.CENTER)
        if d.get("caption"):
            textbox(s, 0.75, 6.0, 11.8, 0.5, d["caption"], 14, MUTED, align=PP_ALIGN.CENTER)
        return s

    def table(self, d):
        s = self.new()
        self.chrome(s, d.get("title", ""))
        cols, rows = d.get("columns", []), d.get("rows", [])
        if len(cols) > 6 or len(rows) > 8:
            warnings.append(f"第 {self.n} 页表格过大（{len(cols)} 列 × {len(rows)} 行，建议 ≤ 6×8）")
        rows = rows[:12]
        nr, nc = len(rows) + 1, max(len(cols), 1)
        row_h = min(0.6, 4.9 / nr)
        gt = s.shapes.add_table(nr, nc, inch(0.75), inch(1.7), inch(11.8), inch(row_h * nr)).table
        for c in range(nc):
            gt.columns[c].width = inch(11.8 / nc)
        for r in range(nr):
            gt.rows[r].height = inch(row_h)
            for c in range(nc):
                cell = gt.cell(r, c)
                val = cols[c] if r == 0 else (rows[r - 1][c] if c < len(rows[r - 1]) else "")
                cell.fill.solid()
                cell.fill.fore_color.rgb = rgb(self.accent if r == 0 else (BG_SOFT if r % 2 == 0 else WHITE))
                cell.margin_left = cell.margin_right = inch(0.12)
                cell.vertical_anchor = MSO_ANCHOR.MIDDLE
                tf = cell.text_frame
                tf.word_wrap = True
                run = tf.paragraphs[0].add_run()
                set_font(run, 15 if r == 0 else 14, WHITE if r == 0 else INK, r == 0)
                run.text = str(val)
        return s

    def image(self, d):
        s = self.new()
        self.chrome(s, d.get("title", ""))
        path = os.path.join(self.base, d.get("image", ""))
        if not os.path.isfile(path):
            raise SystemExit(f"错误：第 {self.n} 页图片不存在：{d.get('image')}")
        from PIL import Image
        with Image.open(path) as im:
            iw, ih = im.size
        box_w, box_h = 11.8, 4.8 if d.get("caption") else 5.2
        scale = min(box_w / iw, box_h / ih)
        w, h = iw * scale, ih * scale
        s.shapes.add_picture(path, inch(0.75 + (box_w - w) / 2), inch(1.6 + (box_h - h) / 2), inch(w), inch(h))
        if d.get("caption"):
            textbox(s, 0.75, 6.5, 11.8, 0.4, d["caption"], 13, MUTED, align=PP_ALIGN.CENTER)
        return s

    def quote(self, d):
        s = self.new(BG_SOFT)
        textbox(s, 1.0, 1.0, 2, 1.6, "“", 120, self.accent, True)
        textbox(s, 1.6, 2.3, 10.2, 2.6, d.get("quote", ""), 30, INK, True, anchor=MSO_ANCHOR.MIDDLE, spacing=1.3)
        textbox(s, 1.6, 5.2, 10.2, 0.6, ("— " + d["author"]) if d.get("author") else "", 18, MUTED)
        return s

    def build(self, out):
        slides = self.spec.get("slides", [])
        if not slides:
            raise SystemExit("错误：slides 为空")
        for d in slides:
            layout = d.get("layout", "bullets")
            fn = getattr(self, layout, None)
            if fn is None or layout.startswith("_") or layout in ("new", "chrome", "build", "bullets_into"):
                raise SystemExit(f"错误：不支持的 layout：{layout}")
            s = fn(d)
            if d.get("notes"):
                s.notes_slide.notes_text_frame.text = d["notes"]
            print(f"{self.n:>2}. [{layout}] {d.get('title') or d.get('quote', '')[:20]}")
        os.makedirs(os.path.dirname(os.path.abspath(out)), exist_ok=True)
        self.prs.save(out)


def main():
    if len(sys.argv) != 3:
        raise SystemExit(__doc__)
    src, out = sys.argv[1], sys.argv[2]
    try:
        with open(src, encoding="utf-8") as f:
            spec = json.load(f)
    except json.JSONDecodeError as e:
        raise SystemExit(f"错误：JSON 格式不对：{e}")
    deck = Deck(spec, os.path.dirname(os.path.abspath(src)))
    deck.build(out)
    Presentation(out)  # re-open as a sanity check
    print(f"OK {out}: {deck.n} 页, {os.path.getsize(out) / 1024:.0f} KB")
    for w in warnings:
        print("警告：" + w)


if __name__ == "__main__":
    main()
