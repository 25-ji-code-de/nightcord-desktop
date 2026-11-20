# 贡献指南 (Contributing Guide)

欢迎通过 Issue 描述问题，通过 Pull Request 提交改进。开发环境与命令见 [docs/development.md](docs/development.md)。

## 🌐 SEKAI 生态

本项目是 [25-ji-code-de](https://github.com/25-ji-code-de) 的 SEKAI 生态应用，公共架构与客户端约定见[生态文档](https://docs.nightcord.de5.net)。

## 🤝 如何贡献

报告问题前搜索已有 [Issues](https://github.com/25-ji-code-de/nightcord-desktop/issues)，提供复现步骤、预期和实际行为、程序版本、Windows 版本及 DPI；视觉问题请附对照截图。功能建议请说明使用场景，大规模改动建议先在 Issue 中讨论范围。

Fork 仓库后，从 `main` 创建短期分支，如 `feature/browser-tabs` 或 `fix/mention-alignment`。将上游设为 `https://github.com/25-ji-code-de/nightcord-desktop.git`，保持分支更新，提交聚焦的 Pull Request。

提交信息使用 [Conventional Commits](https://www.conventionalcommits.org/)：

```text
feat: 添加浏览器标签页
fix: 修复提及列表对齐
docs: 更新 Windows 构建说明
```

常用类型为 `feat`、`fix`、`docs`、`style`、`refactor`、`test`、`chore`、`perf`。每次提交解决一个问题，避免强制推送到公共分支。

## 📝 开发规范

- 主界面保持 Go 原生控件；WebView2 用于独立授权与网页浏览。
- 视觉修改请写明对应的网页源文件或 CSS，并附相同主题、数据、尺寸和 DPI 的前后截图。
- 功能变更应说明触发条件、实际结果和验证方法。涉及状态、协议或缓存时补充能验证行为的测试。
- Go 代码使用 gofmt；保持变更聚焦，不在功能修复中顺带大规模改名。
- 不提交 `.qa`、`.tools`、`build`、`dist`、依赖缓存、账号凭据或个人聊天数据。
- 保留上游版权、SPDX 和第三方许可。更新参考资源时同时更新来源与哈希。

提交前运行 `go vet ./...`、`go test ./...` 和 `python scripts/check-source.py`。并发相关修改运行 `go test -race ./...`；发行或路径修改还应验证构建与打包。完整说明见 [docs/testing.md](docs/testing.md)。

测试尽量使用本机服务、固定数据与生成音频。不要向公共聊天室发送测试消息或音频。报告中移除 Cookie、令牌、回调授权码和个人信息。

## 🔍 代码审查

PR 应说明触发条件、修改后的行为和关联 Issue，记录实际完成的验证。UI 修改附相同尺寸、DPI、主题和数据的前后对照；影响用户行为的改动同时更新文档。维护者审查和相关检查通过后再合并。

## 📜 行为准则与许可

参与项目即表示同意遵守[行为准则](CODE_OF_CONDUCT.md)。安全漏洞按[安全政策](SECURITY.md)私下报告。

本项目采用 AGPL-3.0-only。提交贡献即表示你有权提交这些内容，并同意按项目许可分发；第三方内容须说明来源及许可。

---

Made with 💜 by the [25-ji-code-de](https://github.com/25-ji-code-de) team
