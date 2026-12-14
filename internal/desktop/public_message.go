package desktop

import (
	"strings"
	"unicode/utf16"

	"github.com/egoist/mygo/ui"
)

func utf16Length(text string) int {
	length := 0
	for _, r := range text {
		length++
		if r > 0xffff {
			length++
		}
	}
	return length
}

func avatarColor(name string) ui.Color {
	colors := []string{"#D42F85", "#8062CD", "#00B8A5", "#E362A6", "#7C3AED", "#00B453", "#DD3135", "#9A559B"}
	hash := uint32(2166136261)
	for _, ch := range utf16.Encode([]rune("nightcord:" + name)) {
		hash ^= uint32(ch)
		hash *= 16777619
	}
	return ui.Hex(colors[hash&7])
}

func memberFor(user serverUser) member {
	name := user.Name
	if name == "" {
		name = user.Username
	}
	if name == "" {
		name = "访客"
	}
	return member{id: user.ID, name: name, initial: strings.ToUpper(string([]rune(name)[0])), color: avatarColor(name), profile: user}
}

type member struct {
	id, name, initial string
	color             ui.Color
	profile           serverUser
}

type message struct {
	sender   *serverUser
	role     string
	system   bool
	id       int
	author   member
	when     string
	body     string
	date     string
	mentions []string
	everyone bool
}
