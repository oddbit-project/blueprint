// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package str

import (
	"slices"
	"strings"
)

// Filter cuts all chars not in set, and optionally replaces them
// with the replacement rune
func Filter(s string, set []rune, replacement ...rune) string {
	if s == "" {
		return s
	}
	hasRep := len(replacement) > 0
	result := strings.Builder{}
	for _, v := range s {
		if slices.Contains(set, v) {
			result.WriteRune(v)
		} else {
			if hasRep {
				result.WriteRune(replacement[0])
			}
		}

	}
	return result.String()
}
