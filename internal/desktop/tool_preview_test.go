package desktop

import "testing"

func TestToolMessagePreview(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{"**加粗** 与 *斜体* ~~删除~~ ||隐藏|| `代码`", "加粗 与 斜体 删除 隐藏 代码"},
		{"> 引用\n> 第二行\n保留  空格", "引用\n第二行\n保留  空格"},
		{"[re:1] **答复**", "答复"},
		{"[re:1]", "[回复]"},
		{"<$SEKAI:Reply::1> **答复**", "答复"},
		{"**嵌套 *文字* 😀**", "嵌套 文字 😀"},
		{"**未闭合\n普通**", "**未闭合\n普通**"},
		{"<$SEKAI:Format:enc=base64:KirmnIDmlrDkvZzlk4EqKg==>", "最新作品"},
		{"<$SEKAI:Mention:type=user;display=雪:yuki>", "@雪"},
		{"<$SEKAI:Mention:type=all:everyone>", "@everyone"},
		{"[file:https://example.org/a.zip|作品.zip|12]", "作品.zip"},
		{"<$SEKAI:Code:lang=go>\n**literal**\n<&SEKAI>", "**literal**"},
		{"[unknown:**literal**]", "[unknown:**literal**]"},
		{"[img:https://example.org/a.png]", "[图片]"},
		{"**<$SEKAI:Mention:type=user;display=雪:yuki>**", "@雪"},
		{"  \n ", ""},
	} {
		if got := toolMessagePreview(tc.body); got != tc.want {
			t.Errorf("%q: got %q want %q", tc.body, got, tc.want)
		}
	}
}
