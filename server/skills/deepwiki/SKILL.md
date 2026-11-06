---
name: deepwiki
description: 查询 GitHub 开源项目的文档和源码结构：某个仓库是做什么的、架构怎么设计、某个功能在哪个模块实现、API 怎么用、配置项是什么意思。用户提到 GitHub 仓库（owner/repo 或链接）或某个知名开源项目并问到它的内部实现或用法时使用。通过 DeepWiki 连接，不需要账号。
compatibility: 需要能访问 mcp.deepwiki.com。
metadata:
  title: GitHub 项目文档
---
# GitHub 项目文档（DeepWiki）

DeepWiki 为公开的 GitHub 仓库生成了结构化文档。仓库名写成 `owner/repo`，例如 `facebook/react`、`golang/go`。

## 步骤

1. 确定仓库名。用户只说了项目名时，按常识补全（如 React → `facebook/react`）；不确定就用 web_search 查一下。
2. 具体问题直接用 `deepwiki__ask_wiki_question`（repoName + question），问题写具体，例如"useEffect 的清理函数在源码哪里调用"。
3. 要全面了解一个项目时，先用 `deepwiki__read_wiki_structure` 看目录，再用 `deepwiki__read_wiki_contents` 读相关章节，不要一次读完整个仓库的文档。
4. 回答时说明信息来自 DeepWiki 生成的文档，涉及具体文件时给出文件路径。DeepWiki 的内容可能落后于最新代码，用户问到最新版本的变化时提醒一句。

只支持公开仓库；私有仓库会返回错误。
