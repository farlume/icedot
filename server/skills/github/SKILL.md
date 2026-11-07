---
name: github
description: 读写用户自己的 GitHub 仓库：浏览和搜索代码、读文件、看提交和分支，查看、创建、评论 Issue 和 Pull Request，创建分支、提交文件改动、发起 PR。用户提到"我的仓库""我的 repo"、要查/改自己 GitHub 上的代码、Issue 或 PR 时使用。需要用户连接自己的 GitHub 令牌；只是了解公开开源项目的实现时优先用 deepwiki。
compatibility: 需要用户在「技能」里填写 GitHub fine-grained 访问令牌。
metadata:
  title: GitHub
---
# GitHub

连接后，GitHub 的工具以 `github__` 开头（具体有哪些以加载技能时列出的为准）。读操作直接执行；写操作（建分支、改文件、开 Issue/PR、评论、合并等）每次都会弹卡片请用户确认。

## 用法

- **先确认身份和仓库**：用户说"我的仓库"但没给名字时，先用 `github__get_me` 拿用户名，再列出或搜索其仓库；仓库名写成 `owner/repo`。
- **读代码**：先看目录结构，再读相关文件，不要一次拉整个仓库。找特定代码用代码搜索并限定 `repo:owner/repo`。
- **改代码**：不要直接往默认分支提交。按"建分支 → 提交改动（多个文件尽量一次提交）→ 开 PR"的顺序做，PR 描述里写清楚改了什么、为什么。用户明确要求直接推到默认分支时才这样做。
- **大改动**：需要运行、测试或批量修改时，可以用 `run_command` 在工作区 `git clone` 公开仓库来分析；但令牌不在沙箱里，私有仓库的读取和所有写入都要通过 `github__` 工具。
- **Issue / PR**：列表默认只给最近的几条，带编号、标题、状态和链接；评论或总结 PR 时先读 diff 和已有评论。
- 回复里涉及仓库、文件、Issue、PR 时附上 GitHub 链接。

返回 401 或 "Bad credentials" 说明令牌无效或已过期；403 或 "Resource not accessible" 说明令牌没有这个仓库或这项权限。请用户在「技能」页面重新连接，并检查令牌的仓库范围和权限。
