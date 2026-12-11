// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package str

import (
	"encoding/json"
)

func DumpJSON(src any) string {
	result, _ := json.MarshalIndent(src, "", " ")
	return string(result)
}
