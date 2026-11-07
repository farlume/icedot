---
name: figma
description: 查看用户的 Figma 设计稿：列出文件里的页面和画板，读某个界面的图层、文案、字号和颜色，把画板或组件导出成 PNG/JPG/SVG/PDF 图片发给用户。用户发来 figma.com 链接，或者问设计稿里有什么、某个页面长什么样、要导出切图时使用。需要用户连接自己的 Figma 账号。
compatibility: 需要用户在「技能」里连接 Figma；导出图片发给用户需要沙箱（run_command、deliver_file）。
metadata:
  title: Figma
---
# Figma

连接后，工具以 `figma__` 开头，都是只读的：

- `figma__get_file`：文件里有哪些页面、每页的顶层画板（名称、节点 ID、尺寸）。
- `figma__get_nodes`：某个画板/组件的图层树，含文字内容、字号、纯色填充。
- `figma__export_images`：把节点渲染成图片，返回下载地址。

`file` 参数直接传用户给的链接即可（`figma.com/design/<key>/…`，带 `?node-id=12-34` 时会自动当作要看的节点），也可以传文件 key。节点 ID 写成 `12:34`。

## 用法

- **用户只给了文件链接**：先 `get_file` 看结构，按用户的问题找到对应画板，再 `get_nodes` 或导出。页面和画板很多时，先告诉用户有哪些，问要看哪个，不要一口气全读。
- **用户给了带 node-id 的链接**：直接 `get_nodes` 或 `export_images`，不必先读整个文件。
- **描述设计稿**：用 `get_nodes` 读图层，概括布局、主要模块和文案；别把整棵图层树贴给用户。图层树看不出视觉效果，涉及"好不好看"的问题时，导出图片发给用户一起看，不要凭图层猜。
- **导出给用户**：`export_images` 拿到地址后，用 `run_command` 下载到工作区（`curl -L -o 首页.png "地址"`，文件名用画板名），再用 `deliver_file` 交付。默认 PNG、2 倍；用户要矢量图用 SVG，打印用 PDF。一次导出很多个时先确认。

报「拒绝访问」时，可能是令牌失效，也可能是这个文件没有分享给用户的 Figma 账号；请用户确认自己能在 Figma 里打开这个文件，必要时在「技能」页面重新连接。
