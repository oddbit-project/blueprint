// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package log

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPrettyOutputEscapesControlCharacters(t *testing.T) {
	const message = "GET /a\nforged\x1b[2J\u009b\u202e\u2028é ok"
	const escaped = `GET /a\nforged\x1b[2J\u009b\u202e\u2028é ok`

	stdout := os.Stdout
	r, w, err := os.Pipe()
	require.NoError(t, err)
	os.Stdout = w
	t.Cleanup(func() { os.Stdout = stdout })

	cfg := NewDefaultConfig()
	cfg.NoColor = true
	EnableFileOutput(cfg, filepath.Join(t.TempDir(), "test.log"))
	SetFileFormat(cfg, LogFmtPretty)
	out, err := buildLogWriter(cfg)
	require.NoError(t, err)
	t.Cleanup(func() { _ = CloseLogFiles() })

	quoted := strings.NewReplacer("\n", `\n`, "\x1b", `\u001b`).Replace(message)
	_, err = out.Write([]byte(`{"level":"info","message":"` + quoted + `","a\nb":"x\ny","list":["\u009b\u007f"],"map":{"k\u009b":"\u202e"}}` + "\n"))
	require.NoError(t, err)
	require.NoError(t, w.Close())
	os.Stdout = stdout

	console, err := io.ReadAll(r)
	require.NoError(t, err)
	file, err := os.ReadFile(cfg.FilePath)
	require.NoError(t, err)

	for name, output := range map[string]string{"console": string(console), "file": string(file)} {
		assert.Contains(t, output, escaped, name)
		assert.NotContains(t, output, "\u009b", name)
		assert.NotContains(t, output, "\u007f", name)
		assert.NotContains(t, output, "\u202e", name)
		assert.Equal(t, 1, strings.Count(output, "\n"), name)
	}
}
