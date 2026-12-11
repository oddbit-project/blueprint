// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package backend

type Authenticator interface {
	ValidateUser(userName string, secret string) (bool, error)
}
