package desktop

import (
	"github.com/egoist/mygo/ui"
	"strings"
)

var helpEntries = [][2]string{
	{"搜索聊天记录", "输入关键词进行搜索；您可以按发送者或日期进行筛选，点击搜索结果即可跳转至原始消息。搜索范围涵盖当前聊天窗口中已加载的聊天记录（包括保存在您浏览器本地的数据），但不包含尚未加载的服务器端记录。您可以使用 Ctrl / ⌘ + K 快捷键快速打开搜索功能。"},
	{"收件箱与 @ 提及", "收件箱会汇总当前聊天室中提及你或“@everyone”的消息。你发送的消息以及 AI 的回复不包含在内。你可以筛选未读消息，将单条消息标记为“已读”或“未读”，也可以将所有消息标记为“已读”。仅打开收件箱并不会清除未读计数；只有当你点击某条消息时，它才会被标记为“已读”。“已读/未读”状态存储在你当前使用的浏览器本地。"},
	{"管理我的任务", "创建订单时，请选择“黑票”或“红票”。黑票用于任务；一旦将票据放置在轨道上，计时便立即开始。红票打印后，可通过拖放操作将其关联至任务，也可选中该票据并将其分配给特定任务。您可以通过拖动轨道、水平滑动屏幕，或使用两侧的滚轮来查看其他任务。工时记录表始终可见，所有的打卡（开始/结束）记录均会被存储并累积。任务保存在当前浏览器中，并按房间及用户身份进行分类管理。"},
	{"发送消息、表情与附件", "按“回车键”（Enter）发送消息，按“Shift + 回车键”换行；每条消息最多可包含 256 个字符。输入“@”可选择成员或 AI，输入“::”可选择表情符号。使用输入框旁边的附件按钮，可以上传图片、音乐或文件。点击消息上的回复按钮，即可引用原消息。"},
	{"账号和成员资料", "点击成员的头像或昵称，即可查看其个人资料。您可以通过点击侧边栏底部的个人头像来修改访客昵称，也可以前往“SEKAI Pass”编辑您的账户详情。访客身份基于浏览器 Cookie；即使昵称相同，也会被视为不同的身份。"},
	{"语音聊天", "语音聊天功能目前可在测试房间及默认房间中使用，需登录 SEKAI Pass 账号。进入语音聊天后，您可以控制麦克风、收听他人发言或退出通话；请务必授予浏览器访问麦克风的权限。侧边栏中的摄像头图标目前仅用于显示状态。"},
	{"外观与导航", "点击齿轮图标可进入设置界面，在此您可以调整配色方案及成员列表的布局。使用双箭头图标可展开或收起成员列表；选择“首页”（Home）则可返回至聊天界面的底部。搜索、收件箱、任务和帮助等功能会在主内容区域内打开；您可以按下 Esc 键或点击“返回聊天”选项以退出当前页面。"},
	{"连接或保存失败", "如果连接中断，系统会自动尝试恢复。若您无法发送数据，请等待连接恢复；如果登录会话已过期，请重新登录。若收到无法保存数据的提示，请检查网站存储功能是否已被禁用，或存储空间是否已满；任何未保存的任务或“已读”状态更新，仅在当前页面会话期间有效。"},
	{"私信", "私信功能暂未上线；待系统架构确定后，该功能将被整合进来。目前，在聊天区域发送的消息，房间内的所有成员均可见。"},
	{"法律条款", "用户协议、隐私政策、版权声明和开源许可。"},
	{"免责声明", "Nightcord 是受《Project SEKAI》启发的非官方、非商业粉丝作品，与 SEGA、Colorful Palette、Crypton Future Media 等权利方无官方关联。角色、贴纸、音乐和音效等游戏素材的版权归各自权利人所有。"},
}

func (a *desktop) helpPanel(c *ui.Context) {
	a.panelFrame(c, "help", "帮助", "help", func() {
		ui.Text(c, "关于 Nightcord，你可能想知道的事。").FontSize(13).LineHeight(1.6).TextColor(a.theme.TextMuted).Margin(0, 0, 20, 0)
		a.toolInput(c, "help-query", "搜索帮助", "搜索帮助内容", &a.helpQuery)
		if a.helpRenderedQuery != a.helpQuery {
			a.helpRenderedQuery = a.helpQuery
			for i := range a.helpExpanded {
				a.helpExpanded[i] = strings.TrimSpace(a.helpQuery) != ""
			}
		}
		ui.Column(c).Margin(24, 0, 0, 0).Children(func() {
			found := 0
			for i, entry := range helpEntries {
				text := entry[0] + entry[1]
				if i == 10 {
					text += "Disclaimer" + strings.Join(helpDisclaimer, "")
				}
				if !strings.Contains(strings.ToLower(text), strings.ToLower(strings.TrimSpace(a.helpQuery))) {
					continue
				}
				found++
				open := a.helpExpanded[i]
				ui.Column(c.Key(i)).BorderWidth(0, 0, 1, 0).BorderColor(ui.RGBA(255, 255, 255, .12)).Children(func() {
					ui.ButtonBase(c).Label(entry[0]).Height(55).Padding(18, 4, 18, 0).OnClick(func() { a.helpExpanded[i] = !a.helpExpanded[i] }).Children(func() {
						ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
							ui.Text(c, entry[0]).FontSize(14).Grow(1)
							sign := "+"
							if open {
								sign = "−"
							}
							ui.Text(c, sign).FontSize(18).LineHeight(20.0 / 18).TextColor(a.theme.TextMuted)
						})
					})
					if open {
						if i < 9 {
							a.helpParagraph(c, entry[1], 13)
						}
						if i == 9 {
							ui.Row(c).Gap(24).Wrap().Margin(0, 0, 20, 0).Children(func() {
								for _, link := range [][2]string{{"用户协议", "https://docs.nightcord.de5.net/legal/complete/terms-nightcord"}, {"隐私政策", "https://docs.nightcord.de5.net/legal/complete/privacy-nightcord"}, {"版权声明", "https://github.com/25-ji-code-de/nightcord/blob/main/README.md#版权声明"}, {"开源许可", "https://github.com/25-ji-code-de/nightcord/blob/main/LICENSE"}} {
									ui.Box(c).Height(36).Justify(ui.Center).Children(func() { a.webLink(c, link[0], link[1]).FontSize(12).TextColor(a.theme.TextMuted).Underline() })
								}
							})
						}
						if i == 10 {
							for _, paragraph := range helpDisclaimer[:3] {
								a.helpParagraph(c, paragraph, 13)
							}
							width, _ := c.MeasureText(0, ui.Span{Text: "0", Font: a.theme.Font, Size: 13})
							ui.RichText(c).MaxWidth(width*70).FontSize(13).LineHeight(1.9).TextColor(a.theme.TextMuted).Margin(0, 0, 20, 0).Children(func() {
								ui.Text(c, "如果您是权利人，认为站内内容侵犯了您的权益，请通过 ")
								a.webLink(c, "GitHub Issues", "https://github.com/25-ji-code-de/nightcord/issues").Underline().TextColor(a.theme.TextMuted)
								ui.Text(c, " 联系维护者，并附上相关内容的位置。")
							})
							a.helpParagraph(c, helpDisclaimer[3], 12)
						}
					}
				})
			}
			if found == 0 {
				a.toolEmpty(c, "没有匹配的帮助内容。")
			}
		})
		ui.Row(c).Gap(24).Margin(24, 0, 0, 0).Children(func() {
			ui.Box(c).Height(36).Justify(ui.Center).Children(func() {
				a.webLink(c, "项目文档", "https://github.com/25-ji-code-de/nightcord#readme").FontSize(12).TextColor(a.theme.TextMuted)
			})
			ui.Box(c).Height(36).Justify(ui.Center).Children(func() {
				a.webLink(c, "反馈问题", "https://github.com/25-ji-code-de/nightcord/issues").FontSize(12).TextColor(a.theme.TextMuted)
			})
		})
	})
}

var helpDisclaimer = []string{
	"Nightcord 是受《Project SEKAI》启发的非官方、非商业粉丝作品，与 SEGA、Colorful Palette、Crypton Future Media 等权利方无官方关联。",
	"角色、贴纸、音乐和音效等游戏素材的版权归各自权利人所有。若要转载或商用这些素材，请遵守权利方的授权要求。AGPL-3.0-only 开源许可仅适用于 Nightcord 的原创代码。",
	"本服务按现状提供。有关服务中断、数据丢失等情形的责任限制及例外，请参阅「法律条款」中的用户协议。",
	"使用本网站即表示您已阅读并同意上述条款。",
}

func (a *desktop) helpParagraph(c *ui.Context, text string, size float32) {
	// CSS max-width:70ch, measured using the active font's zero glyph.
	width, _ := c.MeasureText(0, ui.Span{Text: "0", Font: a.theme.Font, Size: size})
	ui.Text(c, text).MaxWidth(width*70).FontSize(size).LineHeight(1.9).TextColor(a.theme.TextMuted).Margin(0, 0, 20, 0)
}
