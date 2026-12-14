package desktop

import "strings"

const uploadPendingNotice = "附件尚未插入，请等待上传完成，或移除上传占位文本后发送。"

// Markers live only in the public composer. Text offsets here are rune offsets,
// as required by MyGo; the message budget still uses JavaScript UTF-16 units.
func (u *attachmentUpload) placeholderRange(draft string) (int, int, bool) {
	if u.placeholder == "" || strings.Count(draft, u.placeholder) != 1 {
		return 0, 0, false
	}
	at := strings.Index(draft, u.placeholder)
	start := len([]rune(draft[:at]))
	return start, start + len([]rune(u.placeholder)), true
}

func (a *desktop) beginUploadPlaceholder(u *attachmentUpload) {
	if a.upload != u || a.activeScope != u.scope || a.draft != u.draft {
		return
	}
	r := []rune(a.draft)
	start := max(0, min(u.start, len(r)))
	end := max(start, min(u.end, len(r)))
	marker := "[上传中: " + u.name + "...]"
	next := string(r[:start]) + marker + string(r[end:])
	// A long filename or full draft must not make the editor exceed its budget.
	if utf16Length(next) > 256 || strings.Contains(a.draft, marker) {
		return
	}
	u.placeholder, u.placeholderDraft, u.replaced = marker, next, string(r[start:end])
	a.draft = next
	caret := start + len([]rune(marker))
	a.setUploadSelection(caret, caret)
	a.persist()
}

func (a *composerState) setUploadSelection(start, end int) {
	a.pendingCaret = nil
	a.pendingSelection = &[2]int{start, end}
	a.completionText, a.completionStart, a.completionEnd = a.draft, start, end
	a.completion = completionState{}
}

func uploadSelectionOffset(pos, start, end, size int) int {
	if pos <= start {
		return pos
	}
	if pos < end {
		return start + size
	}
	return pos + size - (end - start)
}

func (a *desktop) replaceUploadPlaceholder(value string, start, end int) bool {
	r := []rune(a.draft)
	next := string(r[:start]) + value + string(r[end:])
	if value != "" && utf16Length(next) > 256 {
		return false
	}
	anchor, caret := a.completionStart, a.completionEnd
	if a.pendingCaret != nil {
		anchor, caret = *a.pendingCaret, *a.pendingCaret
	}
	size := len([]rune(value))
	a.draft = next
	if a.connectionError == uploadPendingNotice {
		a.connectionError = ""
	}
	a.setUploadSelection(
		max(0, min(uploadSelectionOffset(anchor, start, end, size), len([]rune(next)))),
		max(0, min(uploadSelectionOffset(caret, start, end, size), len([]rune(next)))))
	return true
}

func (a *desktop) removeUploadPlaceholder(u *attachmentUpload) {
	if a.activeScope != u.scope {
		return
	}
	if start, end, ok := u.placeholderRange(a.draft); ok {
		untouched := a.draft == u.placeholderDraft && a.completionStart == end && a.completionEnd == end
		// Restore the replaced selection on cancellation/failure. If the user
		// filled the budget meanwhile, remove only the temporary marker.
		if !a.replaceUploadPlaceholder(u.replaced, start, end) {
			a.replaceUploadPlaceholder("", start, end)
		} else if untouched {
			a.setUploadSelection(start, start+len([]rune(u.replaced)))
		}
		u.placeholder = ""
		a.persist()
	} else if u.placeholder != "" {
		// A copied marker is ambiguous for success, but all exact temporary
		// markers can be removed on explicit cancel/failure without losing text.
		for strings.Contains(a.draft, u.placeholder) {
			at := strings.LastIndex(a.draft, u.placeholder)
			start := len([]rune(a.draft[:at]))
			a.replaceUploadPlaceholder("", start, start+len([]rune(u.placeholder)))
		}
		u.placeholder = ""
		a.persist()
	}
}

func (a *desktop) savedUploadDraft() string {
	u := a.upload
	if u != nil && a.activeScope == u.scope {
		if _, _, ok := u.placeholderRange(a.draft); ok {
			next := strings.Replace(a.draft, u.placeholder, u.replaced, 1)
			if utf16Length(next) <= 256 {
				return next
			}
		}
		if u.placeholder != "" {
			return strings.ReplaceAll(a.draft, u.placeholder, "")
		}
	}
	return a.draft
}
