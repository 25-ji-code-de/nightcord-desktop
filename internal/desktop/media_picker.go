package desktop

import (
	"github.com/egoist/mygo/ui"
	"sort"
	"strings"
)

var mediaCategoryOrder = strings.Fields("smileys_&_emotion people_&_body animals_&_nature food_&_drink travel_&_places activities objects symbols flags bilibili lark rednote tieba ick saki hnm shiho mnr hrk airi szk khn an akt toya tks emu nene rui knd mfy ena mzk miku rin len luka meiko kaito text")
var mediaCategoryNames = map[string]string{
	"smileys_&_emotion": "表情", "people_&_body": "人物", "animals_&_nature": "自然", "food_&_drink": "食物", "travel_&_places": "地点", "activities": "活动", "objects": "物品", "symbols": "符号", "flags": "旗帜", "bilibili": "哔哩哔哩", "lark": "飞书", "rednote": "小红书", "tieba": "贴吧",
	"ick": "星乃一歌", "saki": "天马咲希", "hnm": "望月穗波", "shiho": "日野森志步", "mnr": "花里实乃理", "hrk": "桐谷遥", "airi": "桃井爱莉", "szk": "日野森雫", "khn": "小豆泽心羽", "an": "白石杏", "akt": "东云彰人", "toya": "青柳冬弥", "tks": "天马司", "emu": "凤笑梦", "nene": "草薙宁宁", "rui": "神代类", "knd": "宵崎奏", "mfy": "朝比奈真冬", "ena": "东云绘名", "mzk": "晓山瑞希", "miku": "初音未来", "rin": "镜音铃", "len": "镜音连", "luka": "巡音流歌", "meiko": "MEIKO", "kaito": "KAITO", "text": "文字",
}

func mediaCategoryName(category string) string {
	if s := mediaCategoryNames[category]; s != "" {
		return s
	}
	return category
}
func (a *desktop) mediaCategories(kind string) []string {
	seen := map[string]bool{}
	if kind == "emoji" {
		for _, e := range emojis {
			seen[e.Category] = true
		}
	} else {
		for _, s := range a.stickers {
			seen[s.category] = true
		}
	}
	var categories []string
	for _, category := range mediaCategoryOrder {
		if seen[category] {
			categories = append(categories, category)
			delete(seen, category)
		}
	}
	var extra []string
	for category := range seen {
		extra = append(extra, category)
	}
	sort.Strings(extra)
	return append(categories, extra...)
}

func (a *desktop) mediaPicker(c *ui.Context) {
	width := float32(432)
	if a.completion.query != "" {
		width = 280
	}
	viewport, _ := c.Size()
	width = min(width, viewport-32)
	ui.Column(c.Key("media-picker")).Bind(&a.alerts.completion).Label("输入补全").Absolute().Left(a.mobileSize(16, 12)).Bottom(a.mobileSize(85, 76)).Width(width).Radius(a.radius(4)).Background(ui.Hex("#2F3136")).Border(1, ui.Hex("#202225")).Shadow(0, -4, 12, 0, ui.RGBA(0, 0, 0, .3)).Children(func() {
		a.mediaPickerContent(c, &a.completion, &a.pickerCategory, &a.pickerList, &a.completionReveal, func(o completionOption) { a.chooseCompletion(o, c) })
	})
}
func (a *desktop) mediaPickerContent(c *ui.Context, state *completionState, selectedCategory *string, list *ui.ListState, reveal *bool, choose func(completionOption)) {
	// The local library remains in Settings. Keep this popup's full height
	// for the same category strip and media grid as main.
	mainDM := !a.devFeatures && a.privatePicker.open && a.privatePicker.source == "dm"
	categoryHeight := float32(30)
	if mainDM {
		categoryHeight = a.mobileSize(30, 44)
	}
	categories := a.mediaCategories(state.kind)
	valid := false
	for _, category := range categories {
		if category == *selectedCategory {
			valid = true
		}
	}
	if !valid && len(categories) > 0 {
		*selectedCategory = categories[0]
	}
	options := a.pickerOptions(state.kind, state.query, *selectedCategory)
	grid := state.query == ""

	if len(categories) == 0 {
		ui.Column(c).Padding(16).Gap(8).Children(func() {
			if a.stickersError != "" {
				ui.Text(c, a.stickersError).FontSize(13)
				ui.Button(c, "重试加载贴纸").OnClick(a.loadStickers)
			} else {
				ui.Text(c, "正在加载贴纸…").FontSize(13)
			}
		})
		return
	}
	if grid {
		ui.ScrollHorizontal(c.Key("media-categories")).Height(categoryHeight+17).Shrink(0).Padding(8).BorderWidth(0, 0, 1, 0).BorderColor(ui.RGBA(255, 255, 255, .08)).Children(func() {
			ui.Row(c).Gap(4).Children(func() {
				for index, category := range categories {
					b := ui.ButtonBase(c.Key(category)).Label("分类 "+mediaCategoryName(category)).Shrink(0).Height(categoryHeight).Padding(5, 9).Radius(a.radius(4)).TextColor(ui.Hex("#B9BBBE")).Center()
					if mainDM {
						b.TabStop(category == *selectedCategory).AccessSelected(category == *selectedCategory)
						if category == *selectedCategory && a.privatePicker.focus {
							b.Focus()
							a.privatePicker.focus = false
						}
						selectCategory := func(next int) {
							*selectedCategory = categories[(next+len(categories))%len(categories)]
							state.selected = 0
							list.ScrollTo(0, ui.Start)
							a.privatePicker.focus = true
						}
						b.OnShortcut(0, ui.KeyRight, func() { selectCategory(index + 1) })
						b.OnShortcut(0, ui.KeyLeft, func() { selectCategory(index - 1) })
						b.OnShortcut(0, ui.KeyHome, func() { selectCategory(0) })
						b.OnShortcut(0, ui.KeyEnd, func() { selectCategory(len(categories) - 1) })
					}
					if category == *selectedCategory || b.Hovered() {
						b.Background(ui.Hex("#40444B")).TextColor(ui.Hex("#FFFFFF"))
					}
					b.OnClick(func() { *selectedCategory = category; state.selected = 0; list.ScrollTo(0, ui.Start) }).Children(func() { ui.Text(c, mediaCategoryName(category)).FontSize(12).SingleLine() })
				}
			})
		})
	}
	if len(options) == 0 {
		ui.Text(c, "没有匹配的表情或贴纸").Padding(16).FontSize(13)
		return
	}
	columns := 1
	rowHeight := float32(52)
	if grid {
		columns = 5
		if width, _ := c.Size(); width <= 520 {
			columns = 4 // main css/app-shell/autocomplete.css viewport breakpoint
		}
		rowHeight = 70
	}
	rows := (len(options) + columns - 1) / columns
	maxHeight := float32(292)
	if mainDM {
		_, h := c.Size()
		maxHeight = min(maxHeight, min(float32(360), h*.45)-categoryHeight-19)
	}
	if *reveal {
		list.ScrollTo(state.selected/columns, ui.Center)
		*reveal = false
	}
	ui.List(c.Key("media-items-"+state.kind), list, rows, func(row int) {
		ui.Row(c).FillWidth().Height(rowHeight).Gap(4).Children(func() {
			for col := 0; col < columns; col++ {
				i := row*columns + col
				if i >= len(options) {
					ui.Box(c).Grow(1).Basis(0).MinWidth(0).Padding(4).Border(1, ui.Transparent)
					continue
				}
				o := options[i]
				label := "贴纸 ["
				value := o.label
				if o.emoji != nil {
					label = "表情 "
					value = o.label
				} else {
					value = "[" + o.sticker.code + "]"
					label = "贴纸 "
				}
				b := ui.ButtonBase(c.Key(value)).Label(label+value).Tooltip(value).Grow(1).Basis(0).MinWidth(0).Height(rowHeight-4).Padding(4).Radius(a.radius(4)).Border(1, ui.Transparent).TextColor(ui.Hex("#B9BBBE"))
				if b.Hovered() || i == state.selected {
					b.Background(ui.Hex("#40444B")).BorderColor(ui.RGBA(255, 255, 255, .08)).TextColor(ui.Hex("#FFFFFF"))
				}
				b.OnClick(func() { choose(o) }).Children(func() {
					picture := func() {
						if o.emoji != nil {
							a.emojiImage(c, o.emoji, 38)
							return
						}
						src, err := a.localOrNetworkImage(c, o.sticker.url, 256)
						if err != nil {
							ui.Text(c, "[贴纸]").Size(38, 38).FontSize(10)
						} else if src != nil {
							ui.Image(c, src).Size(38, 38).Fit(ui.Contain)
						} else {
							ui.Box(c).Size(38, 38)
						}
					}
					if grid {
						ui.Column(c).Fill().AlignItems(ui.Center).Children(func() {
							ui.Box(c).Height(40).Center().Children(picture)
							ui.Text(c, strings.Trim(o.label, ":")).FontSize(10).LineHeight(1.6).FillWidth().SingleLine().TextAlign(ui.Center)
						})
					} else {
						ui.Row(c).Fill().Gap(8).AlignItems(ui.Center).Children(func() {
							picture()
							ui.Column(c).Grow(1).MinWidth(0).Children(func() {
								ui.Text(c, o.label).FontSize(13).SingleLine()
								ui.Text(c, mediaCategoryName(o.detail)).FontSize(11).TextColor(a.theme.TextMuted).SingleLine()
							})
						})
					}
				})
			}
		})
	}).Height(min(maxHeight, float32(rows)*rowHeight+12)).Padding(8).FillWidth()
}
