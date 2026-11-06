---
name: pptx
description: 制作 PowerPoint 演示文稿（.pptx）：汇报、方案、课件、路演、总结等，包含封面、章节页、要点、双栏对比、数据卡片、表格、图表和引用。用户要"PPT"、"幻灯片"、"演示文稿"、"做个 deck"时使用。
compatibility: 需要 icedot 工作区：run_command 沙箱（Python 3.12 + python-pptx、LibreOffice、中文字体）、write_file、deliver_file。
metadata:
  title: PPT 演示文稿
---
# PPT 演示文稿

用 JSON 描述每一页，再用脚本生成 .pptx（16:9，统一配色和版式）。

## 步骤
1. 先列大纲：受众、目的、页数（一般 6–15 页）。一页只讲一件事，标题写成结论句（如"Q3 收入同比增长 32%"，而不是"收入情况"）。
2. 需要图表时，先用 matplotlib 画图保存到 `deck/` 下（`plt.savefig('deck/chart.png', dpi=200, bbox_inches='tight')`，中文字体已配置好）。
3. 用 write_file 写 `deck/<名称>.json`（格式见下）。
4. 运行：
   ```bash
   python <技能目录>/scripts/build_pptx.py deck/<名称>.json out/<名称>.pptx
   ```
   脚本会打印每页摘要和"文字过多"等警告；有警告时精简文字后重新生成。
5. 用 deliver_file 交付：`path="out/<名称>.pptx"`。回复里列出页面大纲（每页一行）。
6. 用户还想要 PDF 版时：`soffice --headless --convert-to pdf --outdir out out/<名称>.pptx`，再交付 PDF。

## JSON 格式
```json
{
  "theme": "teal",
  "footer": "icedot · 2026",
  "slides": [
    {"layout": "cover", "title": "主标题", "subtitle": "副标题", "meta": "汇报人 · 日期"},
    {"layout": "agenda", "title": "目录", "items": ["背景", "方案", "计划"]},
    {"layout": "section", "title": "01 背景", "subtitle": "一句话说明"},
    {"layout": "bullets", "title": "结论句标题", "bullets": ["要点一", "  次级要点（前面两个空格）", "要点二"], "notes": "演讲备注"},
    {"layout": "two_column", "title": "方案对比", "left": {"heading": "方案 A", "bullets": ["…"]}, "right": {"heading": "方案 B", "bullets": ["…"]}},
    {"layout": "stats", "title": "关键数据", "items": [{"value": "32%", "label": "收入同比增长"}, {"value": "1.2万", "label": "新增用户"}]},
    {"layout": "table", "title": "里程碑", "columns": ["阶段", "时间", "负责人"], "rows": [["设计", "3月", "张三"]]},
    {"layout": "image", "title": "趋势", "image": "chart.png", "caption": "图：月度收入"},
    {"layout": "quote", "quote": "引用的话", "author": "出处"},
    {"layout": "closing", "title": "谢谢", "subtitle": "Q&A"}
  ]
}
```
- `theme`：teal（默认）、blue、ink、rose、amber。
- `image` 路径相对 JSON 文件所在目录。
- 每页都可以加 `notes`（演讲者备注）。

## 内容约束（超出会被警告）
- bullets：每页不超过 6 条，每条不超过 40 个汉字；次级要点最多一层。
- stats：2–4 个数据卡片，value 要短（如 "98%"、"3.2亿"）。
- table：不超过 6 列、8 行，单元格文字简短。
- 不编造数据；用户没给数据时，用"示例"标注或先询问。
