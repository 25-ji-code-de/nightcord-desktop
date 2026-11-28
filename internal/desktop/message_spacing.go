package desktop

import (
	"regexp"
	"strconv"
	"strings"
)

// MessageCommands.format on main protects syntax before Pangu, then normalizes
// legacy stamps. Managed rooms and DMs do not use this public-chat command path.
const messageJSSpace = `\t\n\v\f\r \x{00A0}\x{1680}\x{2000}-\x{200A}\x{2028}\x{2029}\x{202F}\x{205F}\x{3000}\x{FEFF}`

var messageSpacingProtected = []*regexp.Regexp{
	regexp.MustCompile(`(?m)<\$SEKAI:[A-Za-z][A-Za-z0-9-]*:[^\n>]*>\r?\n[\s\S]*?^<&SEKAI>[` + messageJSSpace + `]*$`),
	regexp.MustCompile(`<\$SEKAI:[A-Za-z][A-Za-z0-9-]*:[^>\n]*>`),
	regexp.MustCompile(`\[([^\]]+)\]`),
	regexp.MustCompile(`\*\*([^*]+)\*\*`),
	regexp.MustCompile(`\*([^*` + messageJSSpace + `][^*]*[^*` + messageJSSpace + `])\*`),
	regexp.MustCompile(`~~([^~]+)~~`),
	regexp.MustCompile(`\|\|([^|]+)\|\|`),
	regexp.MustCompile("`([^`]+)`"),
}

func formatOutgoingMessage(text string) string {
	prefix := "__SEKAI_"
	for strings.Contains(text, prefix) {
		prefix = "_" + prefix
	}
	var protected []string
	for _, pattern := range messageSpacingProtected {
		text = pattern.ReplaceAllStringFunc(text, func(value string) string {
			protected = append(protected, value)
			return prefix + strconv.Itoa(len(protected)-1) + "__"
		})
	}
	text = panguText(text)
	for i := len(protected) - 1; i >= 0; i-- {
		text = strings.Replace(text, prefix+strconv.Itoa(i)+"__", protected[i], 1)
	}
	return outgoingStamp.ReplaceAllString(text, "[stamp:${1}]")
}
