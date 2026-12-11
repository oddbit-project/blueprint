// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

//go:build !race
// +build !race

package batchwriter

// Don't skip tests when not using race detector
func init() {
	skipTestsWithRace = false
}
