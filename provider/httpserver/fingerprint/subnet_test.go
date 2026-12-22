// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package fingerprint

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCompareNonStrictSubnet(t *testing.T) {
	stored := &DeviceFingerprint{Fingerprint: "a", IPSubnet: "10.0.0.0/24", UserAgent: "ua", Timezone: "Europe/Lisbon", AcceptLang: "en"}
	with := func(change func(*DeviceFingerprint)) *DeviceFingerprint {
		current := *stored
		current.Fingerprint = "b"
		change(&current)
		return &current
	}
	for name, cfg := range map[string]*Config{"default": NewDefaultConfig(), "privacy": NewPrivacyFriendlyConfig()} {
		g := NewGenerator(cfg)
		assert.True(t, g.Compare(stored, with(func(d *DeviceFingerprint) { d.AcceptLang = "pt" }), false), name)
		assert.False(t, g.Compare(stored, with(func(d *DeviceFingerprint) { d.UserAgent = "other" }), false), name)
		assert.False(t, g.Compare(stored, with(func(d *DeviceFingerprint) { d.IPSubnet = "10.0.1.0/24" }), false), name)
	}

	g := NewGenerator(NewDefaultConfig())
	assert.False(t, g.Compare(stored, with(func(d *DeviceFingerprint) { d.Timezone = "Asia/Tokyo" }), false))
	assert.True(t, g.Compare(stored, with(func(d *DeviceFingerprint) { d.Timezone = defaultTimezone }), false))
	assert.False(t, g.Compare(stored, with(func(d *DeviceFingerprint) { d.Timezone, d.UserAgent = defaultTimezone, "other" }), false))

	// without the timezone, the address must match
	exact := &Config{IncludeUserAgent: true, IncludeTimezone: true, IncludeIPAddress: true}
	noTimezone := func(ip string) *DeviceFingerprint {
		return with(func(d *DeviceFingerprint) { d.Timezone, d.IPAddress = defaultTimezone, ip })
	}
	stored.IPAddress = "10.0.0.1"
	assert.True(t, NewGenerator(exact).Compare(stored, noTimezone("10.0.0.1"), false))
	assert.False(t, NewGenerator(exact).Compare(stored, noTimezone("10.0.0.2"), false))
	noIP := &Config{IncludeUserAgent: true, IncludeTimezone: true}
	assert.False(t, NewGenerator(noIP).Compare(stored, noTimezone("10.0.0.1"), false))

	// nothing else to compare
	g = NewGenerator(&Config{IncludeIPAddress: true, UseIPSubnet: true, IncludeAcceptHeaders: true})
	assert.True(t, g.Compare(stored, with(func(d *DeviceFingerprint) { d.AcceptLang = "pt" }), false))
}
