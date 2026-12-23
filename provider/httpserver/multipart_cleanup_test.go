// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package httpserver

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/oddbit-project/blueprint/log"
	httplog "github.com/oddbit-project/blueprint/provider/httpserver/log"
	"github.com/oddbit-project/blueprint/provider/httpserver/security"
	"github.com/oddbit-project/blueprint/provider/httpserver/session"
	"github.com/oddbit-project/blueprint/provider/kv"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const multipartTestContent = "uploaded file content"

// multipartTestUpload sends a file to a real server, over HTTP/1.1 or HTTP/2, and returns the response status
func multipartTestUpload(t *testing.T, router *gin.Engine, http2 bool) int {
	t.Helper()
	router.MaxMultipartMemory = 1 // store every uploaded file on disk

	server := httptest.NewUnstartedServer(router)
	server.EnableHTTP2 = http2
	server.StartTLS()
	defer server.Close() // waits for the request to finish

	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", "file.txt")
	require.NoError(t, err)
	_, err = io.Copy(part, strings.NewReader(multipartTestContent))
	require.NoError(t, err)
	require.NoError(t, form.Close())

	resp, err := server.Client().Post(server.URL+"/upload", form.FormDataContentType(), &body)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	if http2 {
		require.Equal(t, 2, resp.ProtoMajor)
	} else {
		require.Equal(t, 1, resp.ProtoMajor)
	}
	return resp.StatusCode
}

// multipartTestFiles returns the number of files in the temporary directory
func multipartTestFiles(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	return len(entries)
}

func TestMultipartFilesRemoved(t *testing.T) {
	newServer := func(t *testing.T) *Server {
		server, err := NewServer(NewServerConfig(), nil)
		require.NoError(t, err)
		return server
	}

	tests := []struct {
		name   string
		router func(t *testing.T) *gin.Engine
		// handler runs after the uploaded file is read
		handler gin.HandlerFunc
		status  int
		// rejected is true if the request must not reach the handler
		rejected bool
	}{
		{
			name:    "accepted upload",
			router:  func(t *testing.T) *gin.Engine { return newServer(t).Router },
			handler: func(c *gin.Context) { c.Status(http.StatusOK) },
			status:  http.StatusOK,
		},
		{
			name:    "panic in the handler",
			router:  func(t *testing.T) *gin.Engine { return newServer(t).Router },
			handler: func(c *gin.Context) { panic("test") },
			status:  http.StatusInternalServerError,
		},
		{
			name: "rejected by CSRFProtection",
			router: func(t *testing.T) *gin.Engine {
				server := newServer(t)
				_, err := server.UseSession(session.NewConfig(), kv.NewMemoryKV(), nil)
				require.NoError(t, err)
				server.UseCSRFProtection()
				return server.Router
			},
			status:   http.StatusForbidden,
			rejected: true,
		},
		{
			name: "rejected by CSRFProtection on a gin router",
			router: func(t *testing.T) *gin.Engine {
				store, err := session.NewStore(session.NewConfig(), kv.NewMemoryKV(), nil)
				require.NoError(t, err)
				manager, err := session.NewManager(session.NewConfig(), session.ManagerWithStore(store))
				require.NoError(t, err)
				router := gin.New()
				router.Use(manager.Middleware(), security.CSRFProtection(), httplog.HTTPLogMiddleware(log.New("test")))
				return router
			},
			status:   http.StatusForbidden,
			rejected: true,
		},
		{
			name:    "router without logger",
			router:  func(t *testing.T) *gin.Engine { return NewRouter("test", false, nil) },
			handler: func(c *gin.Context) { c.Status(http.StatusOK) },
			status:  http.StatusOK,
		},
		{
			name: "gin router with HTTPLogMiddleware",
			router: func(t *testing.T) *gin.Engine {
				router := gin.New()
				router.Use(httplog.HTTPLogMiddleware(log.New("test")))
				return router
			},
			handler: func(c *gin.Context) { c.Status(http.StatusOK) },
			status:  http.StatusOK,
		},
	}
	for _, tt := range tests {
		for _, http2 := range []bool{false, true} {
			name := tt.name + "/HTTP1"
			if http2 {
				name = tt.name + "/HTTP2"
			}
			t.Run(name, func(t *testing.T) {
				dir := t.TempDir()
				t.Setenv("TMPDIR", dir)

				reached := false
				router := tt.router(t)
				router.POST("/upload", func(c *gin.Context) {
					reached = true
					header, err := c.FormFile("file")
					if !assert.NoError(t, err) {
						return
					}
					file, err := header.Open()
					if !assert.NoError(t, err) {
						return
					}
					defer func() { _ = file.Close() }()
					content, err := io.ReadAll(file)
					assert.NoError(t, err)
					assert.Equal(t, multipartTestContent, string(content))
					assert.Equal(t, 1, multipartTestFiles(t, dir), "the file must be on disk while the handler runs")
					tt.handler(c)
				})

				assert.Equal(t, tt.status, multipartTestUpload(t, router, http2))
				assert.Equal(t, !tt.rejected, reached)
				assert.Zero(t, multipartTestFiles(t, dir), "temporary files left after the request")
			})
		}
	}
}
