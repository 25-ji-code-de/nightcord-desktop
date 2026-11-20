# 安全政策 (Security Policy)

## 🔒 支持的版本

项目目前处于开发预览阶段，尚无长期支持版本；安全修复优先进入当前开发版本。

| 版本 | 支持状态 |
| --- | --- |
| 当前开发版本／最新预览包 | 优先修复 |
| 历史预览包 | 不单独维护，请升级 |

## 🐛 报告漏洞

优先通过 [GitHub Security Advisories](https://github.com/25-ji-code-de/nightcord-desktop/security/advisories/new) 私下报告。该入口需要仓库启用 Private Vulnerability Reporting；若尚未启用，可先发一个不含漏洞细节的 Issue 请求维护者提供私下联系渠道。普通 Issue 是公开的，不会自动转为私密报告；不要上传令牌、Cookie、完整授权回调、个人配置或可利用细节。

## 报告内容与处理

报告可包含受影响版本、系统版本、触发条件、最小复现和预期影响。使用测试账号或本机夹具，避免访问他人的数据。

维护者会评估影响、协商修复与披露时间，并在报告者同意时致谢。当前没有承诺固定响应期限。

## 🔐 桌面端安全边界

应用使用 Windows DPAPI 保存 OAuth 凭据，授权采用 PKCE 和应用协议回调。网页内容不能调用 Go 绑定。更多行为见 [docs/authentication.md](docs/authentication.md) 与 [docs/data-storage.md](docs/data-storage.md)。

---

Made with 💜 by the [25-ji-code-de](https://github.com/25-ji-code-de) team
