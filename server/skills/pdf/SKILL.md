---
name: pdf
description: 生成排版精美的 PDF 文档（报告、方案、简历、说明书、讲义等），支持标题层级、表格、代码、引用、图片和中文。用户要"PDF"、"导出成 PDF"、"做一份可打印的文档"时使用；也可用于合并、拆分、提取 PDF 文本。
compatibility: 需要 icedot 工作区：run_command 沙箱（Python 3.12 + WeasyPrint、中文字体）、write_file、deliver_file。
metadata:
  title: PDF 文档
---
# PDF 文档

PDF 由 Markdown 排版生成：先写 Markdown，再用脚本转成 PDF，最后交付。

## 生成步骤
1. 构思结构：一个 `#` 主标题，`##` 分章节，`###` 分小节。正文段落短一些，多用列表和表格呈现对比、数据。
2. 用 write_file 写入 `doc/<名称>.md`。
3. 运行：
   ```bash
   python <技能目录>/scripts/md2pdf.py doc/<名称>.md out/<名称>.pdf --title "<文档标题>"
   ```
   常用参数：
   - `--cover`：生成封面页（大标题 + `--subtitle` 副标题 + `--author` 署名 + 日期），适合正式报告、方案。
   - `--toc`：在正文前生成目录（按 `##` / `###`）。
   - `--theme teal|blue|ink|rose`：强调色，默认 teal。
4. 脚本输出页数和文件大小；报错时根据错误修改 Markdown 后重试。
5. 用 deliver_file 交付：`path="out/<名称>.pdf"`。回复里一两句话说明内容和页数。

## Markdown 支持
- 表格（GFM）、有序/无序/嵌套列表、任务列表 `- [ ]`、引用、代码块（自动高亮）、分隔线。
- 图片：先在工作区生成（例如用 matplotlib 画图保存为 `doc/chart.png`），再用 `![说明](chart.png)` 引用，路径相对 Markdown 文件。
- 强制分页：单独一行 `<div class="page-break"></div>`。
- 提示框：`> **提示**：……` 会渲染为浅色引用块。

## 写作要求
- 不编造数据；需要数据而用户没给时，写明"示例数据"或先问用户。
- 表格列数不超过 6 列，过宽的内容拆成多张表。
- 中文内容不要在句中插入多余空格。

## 其他 PDF 操作（pypdf / poppler-utils 已安装）
- 提取文本：`pdftotext -layout in.pdf -`
- 合并：`python -c "from pypdf import PdfWriter; w=PdfWriter(); [w.append(f) for f in ['a.pdf','b.pdf']]; w.write('out/merged.pdf')"`
- 页面转图片：`pdftoppm -png -r 80 in.pdf out/page`
- Word / PPT / Excel 转 PDF：`soffice --headless --convert-to pdf --outdir out in.docx`
- 用户上传的图片可用于插图；用户还不能上传 PDF。
