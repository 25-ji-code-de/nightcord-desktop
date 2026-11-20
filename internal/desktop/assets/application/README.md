# Nightcord 应用图标

`nightcord.png` 原样复制自相邻网页项目 `nightcord/icons/icon-512.png`（512×512、RGBA）。

- 来源：The 25-ji-code-de Team / Nightcord，AGPL-3.0-only。
- 原图 SHA256：`4ce33dbdfa7efdc0e79dff72c3190f51d2e473a64775761090b8a17e67ff25ca`。
- `scripts/build-icon.py` 用 Pillow 生成 16、20、24、32、40、48、64、128、256px ICO，再用 GNU windres 编译图标资源。
- `cmd/nightcord/icon_windows_amd64.syso` 由 Go 链接器嵌入 EXE，文件管理器与快捷方式不依赖外置图标文件。
- 同一张 PNG 通过 `Window.SetIcon` 设置窗口／任务栏／Alt+Tab 图标。

主程序仍使用 `CGO_ENABLED=0` 构建；windres 仅用于生成资源，不引入运行时依赖。
