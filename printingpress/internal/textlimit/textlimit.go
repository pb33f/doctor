// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

// Package textlimit shortens UTF-8 text at complete rune boundaries.
package textlimit

import "unicode/utf8"

// Bytes returns the longest prefix of s that fits in n bytes.
func Bytes(s string, n int) string {
	if n >= len(s) {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:max(0, n)]
}

// WithEllipsis limits text to maxLen runes, including three trailing
// dots if the text is shortened and there is room for them.
func WithEllipsis(desc string, maxLen int) string {
	if maxLen <= 0 {
		return ""
	}
	if len(desc) <= maxLen {
		return desc
	}
	// Keep byte offsets into the description while counting characters.
	var count, cut int
	for i := range desc {
		if count == maxLen-3 {
			cut = i
		}
		if count >= maxLen {
			if maxLen <= 3 {
				return desc[:i]
			}
			return desc[:cut] + "..."
		}
		count++
	}
	return desc
}
