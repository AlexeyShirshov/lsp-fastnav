package lsp

// Positions on the wire use UTF-16: this server does not advertise another encoding.
// Columns count runes, independently of bytes and terminal cells.
func RuneToUTF16(text string, col int) int {
	offset := 0
	for _, r := range text {
		if col <= 0 {
			break
		}
		offset++
		if r > 0xffff {
			offset++
		}
		col--
	}
	return offset
}

func UTF16ToRune(text string, offset int) int {
	col := 0
	for _, r := range text {
		width := 1
		if r > 0xffff {
			width = 2
		}
		if offset < width {
			break
		}
		offset -= width
		col++
	}
	return col
}
