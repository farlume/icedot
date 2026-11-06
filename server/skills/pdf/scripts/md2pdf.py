#!/usr/bin/env python3
"""Render a Markdown file to a typeset A4 PDF (WeasyPrint).

usage: md2pdf.py input.md output.pdf [--title T] [--subtitle S] [--author A]
                 [--cover] [--toc] [--theme teal|blue|ink|rose]
"""
import argparse
import datetime
import html
import os
import re
import sys

import markdown
from weasyprint import HTML

THEMES = {"teal": "#0F9E8F", "blue": "#2563EB", "ink": "#1D1D1F", "rose": "#E11D48"}

CSS = r"""
@page {
  size: A4; margin: 20mm 18mm 22mm;
  @bottom-center { content: counter(page) " / " counter(pages); font-size: 8.5pt; color: #8e8e93; }
}
@page cover { margin: 0; @bottom-center { content: none; } }
html { font-family: "Noto Sans CJK SC", "Noto Sans", "DejaVu Sans", sans-serif; font-size: 10.5pt; line-height: 1.75; color: #1d1d1f; }
body { margin: 0; }
.cover { page: cover; height: 297mm; padding: 70mm 22mm 0; box-sizing: border-box; background: #fafafa; border-top: 10mm solid ACCENT; page-break-after: always; }
.cover h1 { font-size: 30pt; line-height: 1.3; border: none; margin: 0 0 12pt; padding: 0; }
.cover .subtitle { font-size: 14pt; color: #48484a; margin-bottom: 40pt; }
.cover .meta { font-size: 10.5pt; color: #6e6e73; border-top: 1px solid #d8d8dc; padding-top: 10pt; width: 70%; }
.toc { page-break-after: always; }
.toc h2 { border: none; padding: 0; }
.toc ul { list-style: none; padding-left: 0; }
.toc ul ul { padding-left: 16pt; }
.toc a { color: #1d1d1f; text-decoration: none; }
.toc a::after { content: leader('.') target-counter(attr(href), page); color: #8e8e93; }
h1 { font-size: 21pt; line-height: 1.3; margin: 0 0 14pt; padding-bottom: 8pt; border-bottom: 2px solid #1d1d1f; }
h2 { font-size: 15pt; line-height: 1.4; margin: 20pt 0 8pt; padding-left: 8pt; border-left: 4px solid ACCENT; }
h3 { font-size: 12.5pt; margin: 14pt 0 6pt; }
h4, h5, h6 { font-size: 11pt; margin: 10pt 0 4pt; }
h1, h2, h3, h4 { break-after: avoid; }
p { margin: 0 0 8pt; text-align: justify; }
ul, ol { margin: 0 0 8pt; padding-left: 18pt; }
li { margin: 2pt 0; }
li > p { margin: 0; }
a { color: ACCENT; text-decoration: none; }
strong { font-weight: 700; }
blockquote { margin: 0 0 10pt; padding: 6pt 12pt; border-left: 3px solid ACCENT; background: #f5f5f7; color: #3a3a3c; }
blockquote p:last-child { margin-bottom: 0; }
code { font-family: "DejaVu Sans Mono", monospace; font-size: 8.8pt; background: #f2f2f4; padding: 1pt 3pt; border-radius: 3pt; }
pre { background: #f5f5f7; border-radius: 6pt; padding: 9pt 11pt; white-space: pre-wrap; word-break: break-all; break-inside: avoid; font-size: 8.6pt; line-height: 1.5; }
pre code { background: none; padding: 0; }
table { border-collapse: collapse; width: 100%; margin: 4pt 0 12pt; font-size: 9.5pt; line-height: 1.5; }
tr { break-inside: avoid; }
th, td { border: 1px solid #d8d8dc; padding: 5pt 7pt; text-align: left; vertical-align: top; }
th { background: #f0f0f3; font-weight: 700; }
tbody tr:nth-child(even) td { background: #fafafb; }
hr { border: none; border-top: 1px solid #d8d8dc; margin: 14pt 0; }
img { max-width: 100%; display: block; margin: 6pt auto; }
.page-break { page-break-after: always; }
li.task { list-style: none; margin-left: -14pt; }
/* pygments (codehilite) */
.codehilite .k, .codehilite .kn, .codehilite .kd { color: #AD3DA4; font-weight: bold; }
.codehilite .s, .codehilite .s1, .codehilite .s2 { color: #C41A16; }
.codehilite .c, .codehilite .c1, .codehilite .cm { color: #707F8C; font-style: italic; }
.codehilite .mi, .codehilite .mf { color: #1C00CF; }
.codehilite .nf, .codehilite .nc { color: #0F68A0; }
"""


LIST_ITEM = re.compile(r"^( *)([-*+]|\d{1,9}[.)])( +)(.*)$")
FENCE = re.compile(r"^ {0,3}(```|~~~)")


def normalize_lists(src):
    """Python-Markdown needs 4-space indents for nested lists; models often
    use 2 or 3. Re-indent list items (and their continuation lines) by depth."""
    out, stack, in_fence, shift = [], [], False, 0
    for line in src.split("\n"):
        if FENCE.match(line):
            in_fence = not in_fence
        if in_fence:
            out.append(line)
            continue
        m = LIST_ITEM.match(line)
        if m:
            indent = len(m.group(1))
            while stack and stack[-1] > indent:
                stack.pop()
            if not stack or stack[-1] < indent:
                stack.append(indent)
            depth = len(stack) - 1
            shift = depth * 4 - indent
            out.append(" " * (depth * 4) + m.group(2) + " " + m.group(4))
        elif line.strip() == "":
            out.append(line)
        elif stack and line.startswith(" "):
            out.append(" " * max(len(line) - len(line.lstrip()) + shift, 0) + line.lstrip())
        else:
            stack, shift = [], 0
            out.append(line)
    return "\n".join(out)


def tasks(body):
    body = re.sub(r"<li>\[ \]\s*", '<li class="task">☐ ', body)
    return re.sub(r"<li>\[[xX]\]\s*", '<li class="task">☑ ', body)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("input")
    ap.add_argument("output")
    ap.add_argument("--title", default="")
    ap.add_argument("--subtitle", default="")
    ap.add_argument("--author", default="")
    ap.add_argument("--cover", action="store_true")
    ap.add_argument("--toc", action="store_true")
    ap.add_argument("--theme", default="teal", choices=sorted(THEMES))
    a = ap.parse_args()

    with open(a.input, encoding="utf-8") as f:
        src = f.read()
    md = markdown.Markdown(extensions=["tables", "fenced_code", "codehilite", "sane_lists", "toc", "attr_list", "md_in_html"],
                           extension_configs={"codehilite": {"guess_lang": False}, "toc": {"toc_depth": "2-3"}})
    body = tasks(md.convert(normalize_lists(src)))

    title = a.title
    if not title:
        m = re.search(r"^#\s+(.+)$", src, re.M)
        title = m.group(1).strip() if m else os.path.splitext(os.path.basename(a.input))[0]

    parts = []
    if a.cover:
        meta = " · ".join(x for x in [a.author, datetime.date.today().strftime("%Y 年 %m 月 %d 日")] if x)
        parts.append(f'<section class="cover"><h1>{html.escape(title)}</h1>'
                     f'<div class="subtitle">{html.escape(a.subtitle)}</div><div class="meta">{html.escape(meta)}</div></section>')
        # The cover carries the title; drop a leading H1 that repeats it.
        body = re.sub(r"^\s*<h1[^>]*>.*?</h1>", "", body, count=1, flags=re.S)
    if a.toc and md.toc_tokens:
        parts.append('<section class="toc"><h2>目录</h2>' + md.toc + "</section>")
    parts.append(body)

    css = CSS.replace("ACCENT", THEMES[a.theme])
    doc = f'<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><title>{html.escape(title)}</title><style>{css}</style></head><body>{"".join(parts)}</body></html>'

    os.makedirs(os.path.dirname(os.path.abspath(a.output)), exist_ok=True)
    base = os.path.dirname(os.path.abspath(a.input))
    rendered = HTML(string=doc, base_url=base, url_fetcher=local_only(base)).render()
    rendered.metadata.title = title
    if a.author:
        rendered.metadata.authors = [a.author]
    rendered.write_pdf(a.output)
    print(f"OK {a.output}: {len(rendered.pages)} 页, {os.path.getsize(a.output) / 1024:.0f} KB")


def local_only(base):
    """Only let the document load files from the workspace."""
    from weasyprint.urls import default_url_fetcher

    root = os.path.realpath("/workspace")

    def fetch(url, *args, **kwargs):
        if url.startswith("file://"):
            path = os.path.realpath(url[len("file://"):])
            if path == root or path.startswith(root + os.sep):
                return default_url_fetcher(url, *args, **kwargs)
        if url.startswith("data:"):
            return default_url_fetcher(url, *args, **kwargs)
        raise ValueError(f"blocked resource: {url}")

    return fetch


if __name__ == "__main__":
    try:
        main()
    except FileNotFoundError as e:
        sys.exit(f"错误：找不到文件 {e.filename}")
