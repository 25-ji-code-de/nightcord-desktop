package desktop

import (
	"github.com/egoist/mygo/ui"
	"strings"
)

var helpEntries = [...][2]string{
	{"消息与动态", "文字聊天下的“消息”显示聊天内容，“动态”显示系统提示和成员进出记录。动态保留当前会话中当前房间、当前身份最近 200 条；切换房间、身份或重新建立会话后清空，不补录离线期间的动态。静音、免打扰和成员提醒开关不影响动态记录。切回消息会保留草稿和阅读位置，首页返回聊天底部。"},
	{"搜索聊天记录", "输入关键词搜索当前公共房已加载的聊天记录，可按发送者昵称、用户 ID 或日期筛选。点击结果或用 Tab、Enter 跳转至原消息。Ctrl + K 打开搜索，Esc 或“返回聊天”保留草稿并返回输入框。尚未加载的服务器历史不在搜索范围内。"},
	{"收件箱与回复、@ 提及", "收件箱汇总当前公共房回复你、提及你或 @everyone 的消息，可按类型和未读筛选。自己发送的消息与 AI 回复不包含在内，同一条消息只收录一次。打开页面不会清除未读计数；点击消息会标为已读，也可单独调整或全部标为已读。已读状态保存在当前设备。"},
	{"提醒、声音与关注", "设置中的“声音与免打扰”调整音量、静音和暂停；“消息提醒”设置新消息、回复、提及的卡片与提示音；“成员动态与关注”管理上线、下线提醒和关注列表。提示音可以试听，暂停不影响收件箱记录。公共房、用户房的关注按当前身份和房间保存。应用运行期间会检查后台私信，未读数显示在纸飞机入口。"},
	{"管理我的任务", "点击“开单”填写黑单任务或红单贴条，确认后交印。黑单取出上轨开始计时，送入打卡钟结束本段；取回后可再次开工或收入抽屉。红单可选择目标任务贴上，也可取下重贴。轨道支持滚轮、横向拖动和键盘操作。任务、累计工时与归档记录按房间和身份保存在当前设备。"},
	{"发送消息、表情与附件", "Enter 发送，Shift + Enter 换行；公共消息最多 256 个字符。输入 @ 选择成员或 AI，输入 :: 选择表情。附件按钮可上传图片、音乐或文件，上传过程中可以取消。点击回复按钮引用消息，点击引用可跳回来源。图片支持放大、缩放、旋转和原尺寸，WAV／MP3 音频卡片支持播放、暂停和进度定位。"},
	{"账号和成员资料", "点击成员头像或昵称查看资料，点击侧边栏底部的个人头像管理当前身份。访客可修改昵称，SEKAI Pass 账号可编辑资料并使用私信、用户房和语音。访客即使昵称相同，也可能是不同身份。公共房的显示状态可设为在线、离开或隐身。"},
	{"语音聊天", "默认房间与测试房间支持语音，需要登录 SEKAI Pass。点击标题栏耳机加入，默认关闭麦克风；接通后可开关麦克风、调整收听音量或退出。说话光圈反映实际音量活动，也可能由音乐或环境噪音触发。请在 Windows 设置中允许麦克风访问。当前使用系统默认设备，摄像头图标仅显示状态。"},
	{"外观与导航", "齿轮设置提供配色、成员列表样式与圆角，以及声音、消息提醒和成员关注分类。双箭头展开或收起成员栏，首页回到聊天底部。搜索、收件箱、任务、帮助与动态在主区域打开；Esc 或“返回聊天”退出工具页。窄窗口通过标题栏菜单打开成员列表，控件支持 Tab 和 Enter。"},
	{"连接或保存失败", "连接中断后会自动尝试恢复，等待重连再发送；登录会话过期时请重新登录。保存失败请检查数据目录权限和磁盘空间；未保存的任务或已读更改只在当前运行期间有效。不要直接删除数据文件来排查，以免丢失已有记录。"},
	{"私信", "双方登录 SEKAI Pass 后，可从成员资料卡发私信申请，待对方接受后交流。支持会话列表、未读、历史补拉、表情与回复；拒收会阻止继续发送，拉黑会隐藏内容和提醒。历史和已读通过服务同步，正文与草稿不写入本地状态文件，退出应用后草稿消失。公共聊天室消息仍对房间成员可见。"},
	{"用户房", "“房间大厅”可创建或加入用户房，房间支持独立聊天、成员列表、表情、回复和断线补拉。有权限的成员可管理房间资料、成员角色及邀请链接的使用次数和有效期；房主可转移所有权或删除房间。离开房间、撤销邀请等操作前请核对目标房间。"},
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
				if entry[0] == "免责声明" {
					text += "Disclaimer" + strings.Join(helpDisclaimer, "")
				}
				if !strings.Contains(strings.ToLower(text), strings.ToLower(strings.TrimSpace(a.helpQuery))) {
					continue
				}
				found++
				open := a.helpExpanded[i]
				ui.Column(c.Key(i)).BorderWidth(0, 0, 1, 0).BorderColor(ui.RGBA(255, 255, 255, .12)).Children(func() {
					// Let font metrics and wrapped titles determine height. A fixed
					// 55px box clipped the CJK line and its 18px vertical padding.
					summary := a.toolFocus(ui.ButtonBase(c)).Label(entry[0]).MinHeight(55).Padding(18, 28, 18, 0).OnClick(func() { a.helpExpanded[i] = !a.helpExpanded[i] })
					summary.Children(func() {
						ui.Text(c, entry[0]).FillWidth().FontSize(14)
						sign := "+"
						if open {
							sign = "−"
						}
						ui.Text(c, sign).Absolute().Right(4).Top(18).FontSize(18).LineHeight(20.0 / 18).TextColor(a.theme.TextMuted)
					})
					if open {
						if entry[0] != "法律条款" && entry[0] != "免责声明" {
							a.helpParagraph(c, entry[1], 13)
						}
						if entry[0] == "法律条款" {
							ui.Row(c).Gap(24).Wrap().Margin(0, 0, 20, 0).Children(func() {
								for _, link := range [][2]string{{"用户协议", "https://docs.nightcord.de5.net/legal/complete/terms-nightcord"}, {"隐私政策", "https://docs.nightcord.de5.net/legal/complete/privacy-nightcord"}, {"版权声明", "https://github.com/25-ji-code-de/nightcord/blob/main/README.md#版权声明"}, {"开源许可", "https://github.com/25-ji-code-de/nightcord/blob/main/LICENSE"}} {
									ui.Box(c).Height(36).Justify(ui.Center).Children(func() {
										a.toolFocus(a.webLink(c, link[0], link[1])).FontSize(12).TextColor(a.theme.TextMuted).Underline()
									})
								}
							})
						}
						if entry[0] == "免责声明" {
							for _, paragraph := range helpDisclaimer[:3] {
								a.helpParagraph(c, paragraph, 13)
							}
							width, _ := c.MeasureText(0, ui.Span{Text: "0", Font: a.theme.Font, Size: 13})
							ui.RichText(c).MaxWidth(width*70).FontSize(13).LineHeight(1.9).TextColor(a.theme.TextMuted).Margin(0, 0, 20, 0).Children(func() {
								ui.Text(c, "如果您是权利人，认为站内内容侵犯了您的权益，请通过 ")
								a.toolFocus(a.webLink(c, "GitHub Issues", "https://github.com/25-ji-code-de/nightcord/issues")).Underline().TextColor(a.theme.TextMuted)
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
		ui.Row(c).Gap(24).Wrap().Margin(24, 0, 0, 0).Children(func() {
			ui.Box(c).Height(36).Justify(ui.Center).Children(func() {
				a.toolFocus(a.webLink(c, "项目文档", "https://github.com/25-ji-code-de/nightcord#readme")).FontSize(12).TextColor(a.theme.TextMuted)
			})
			ui.Box(c).Height(36).Justify(ui.Center).Children(func() {
				a.toolFocus(a.webLink(c, "反馈问题", "https://github.com/25-ji-code-de/nightcord/issues")).FontSize(12).TextColor(a.theme.TextMuted)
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
