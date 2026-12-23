// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"golang.org/x/time/rate"
)

func TestClientRateLimiter_MaxClientsEnforced(t *testing.T) {
	rl := &ClientRateLimiter{
		clients:      make(map[string]*clientEntry),
		rate:         rate.Limit(10),
		burst:        1,
		clientExpiry: 1<<63 - 1, // very long expiry so nothing expires
		maxClients:   3,
	}
	defer rl.Stop()

	// Fill to capacity
	for i := 0; i < 3; i++ {
		rl.GetLimiter(fmt.Sprintf("1.0.0.%d", i))
	}
	assert.Equal(t, 3, len(rl.clients))

	// Add one more — should evict oldest and stay at maxClients
	rl.GetLimiter("2.0.0.1")
	assert.LessOrEqual(t, len(rl.clients), rl.maxClients,
		"client count should not exceed maxClients")
}

func TestRateLimitMiddleware_ClientNetworks(t *testing.T) {
	tests := map[string]struct {
		first, second string
		shared        bool
	}{
		"same address":          {"192.0.2.1", "192.0.2.1", true},
		"IPv4":                  {"192.0.2.1", "192.0.2.2", false},
		"IPv4-mapped":           {"::ffff:192.0.2.1", "::ffff:192.0.2.2", false},
		"IPv4 and its mapped":   {"192.0.2.1", "::ffff:192.0.2.1", true},
		"IPv6 same /64":         {"2001:db8:0:1::1", "2001:db8:0:1:ffff:ffff:ffff:ffff", true},
		"IPv6 other /64":        {"2001:db8:0:1::1", "2001:db8:0:2::1", false},
		"IPv4 clients of NAT64": {"64:ff9b::c000:201", "64:ff9b::c000:202", false},
		"local-use NAT64":       {"64:ff9b:1::c000:201", "64:ff9b:1::c000:202", false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			handler, limiter := RateLimitMiddleware(rate.Limit(0.001), 1)
			defer limiter.Stop()
			router := gin.New()
			router.Use(handler)
			router.GET("/", func(c *gin.Context) {})

			status := func(ip string) int {
				req := httptest.NewRequest(http.MethodGet, "/", nil)
				req.RemoteAddr = "[" + ip + "]:1234"
				w := httptest.NewRecorder()
				router.ServeHTTP(w, req)
				return w.Code
			}
			assert.Equal(t, http.StatusOK, status(tt.first))
			expected := http.StatusOK
			if tt.shared {
				expected = http.StatusTooManyRequests
			}
			assert.Equal(t, expected, status(tt.second))
		})
	}
}

func TestClientRateLimiter_OtherKeys(t *testing.T) {
	rl := NewClientRateLimiter(1, 1)
	defer rl.Stop()
	assert.Same(t, rl.GetLimiter("user-1"), rl.GetLimiter("user-1"))
	assert.NotSame(t, rl.GetLimiter("user-1"), rl.GetLimiter("user-2"))
	assert.Same(t, rl.GetLimiter("192.0.2.1"), rl.GetLimiter("::ffff:192.0.2.1"))
}
