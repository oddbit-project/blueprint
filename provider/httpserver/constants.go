// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package httpserver

const (
	ServerDefaultReadTimeout  = 30
	ServerDefaultWriteTimeout = 60
	ServerDefaultPort         = 5000
	ServerDefaultName         = "http"

	// DefaultMaxJSONBodySize is the request body size limit of ValidateJSON, in bytes
	DefaultMaxJSONBodySize = 10 * 1024 * 1024
)
