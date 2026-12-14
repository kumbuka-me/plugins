package main

import (
	"encoding/base64"
	"html"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const example = `openapi: 3.0.3
info:
  title: Example API
  version: 1.0.0
paths:
  /healthz:
    get:
      summary: Health check
      responses:
        "200":
          description: Healthy
`

func TestParseBlock(t *testing.T) {
	t.Parallel()

	t.Run("inline YAML", func(t *testing.T) {
		t.Parallel()
		spec, err := parseBlock(example)
		require.NoError(t, err)
		assert.Equal(t, []byte(example), spec.original)
		assert.Contains(t, string(spec.canonical), `"openapi":"3.0.3"`)
	})

	t.Run("inline JSON", func(t *testing.T) {
		t.Parallel()
		source := `{"openapi":"3.1.0","info":{"title":"Example","version":"1.0.0"},"paths":{}}`
		spec, err := parseBlock(source)
		require.NoError(t, err)
		assert.Equal(t, []byte(source), spec.original)
	})

	t.Run("legacy source-only configuration is rejected", func(t *testing.T) {
		t.Parallel()
		_, err := parseBlock("source: docs/openapi.yaml")
		require.ErrorContains(t, err, "only OpenAPI")
	})

	t.Run("invalid JSON", func(t *testing.T) {
		t.Parallel()
		_, err := parseBlock(`{"openapi":"3.0.3",}`)
		require.ErrorContains(t, err, "invalid JSON")
	})

	t.Run("invalid YAML", func(t *testing.T) {
		t.Parallel()
		_, err := parseBlock("openapi: [")
		require.ErrorContains(t, err, "invalid YAML")
	})

	t.Run("unsupported version", func(t *testing.T) {
		t.Parallel()
		_, err := parseBlock(strings.Replace(example, "3.0.3", "2.0.0", 1))
		require.ErrorContains(t, err, "only OpenAPI")
	})

	t.Run("required information", func(t *testing.T) {
		t.Parallel()
		_, err := parseBlock(strings.Replace(example, "  title: Example API\n", "", 1))
		require.ErrorContains(t, err, "info.title")
	})

	t.Run("internal reference", func(t *testing.T) {
		t.Parallel()
		source := example + "components:\n  schemas:\n    Original:\n      type: string\n    Alias:\n      $ref: '#/components/schemas/Original'\n"
		spec, err := parseBlock(source)
		require.NoError(t, err)
		assert.Contains(t, string(spec.canonical), `"$ref":"#/components/schemas/Original"`)
	})

	t.Run("external references", func(t *testing.T) {
		t.Parallel()
		for _, reference := range []string{"https://example.com/schema.yaml", "other.yaml#/schemas/Foo", "file:///etc/passwd"} {
			source := example + "components:\n  schemas:\n    Unsafe:\n      $ref: '" + reference + "'\n"
			_, err := parseBlock(source)
			require.ErrorContains(t, err, "external references")
		}
	})

	t.Run("YAML aliases", func(t *testing.T) {
		t.Parallel()
		_, err := parseBlock(example + "x-first: &a text\nx-second: *a\n")
		require.ErrorContains(t, err, "aliases")
	})

	t.Run("duplicate keys", func(t *testing.T) {
		t.Parallel()
		_, err := parseBlock(example + "openapi: 3.1.0\n")
		require.ErrorContains(t, err, "unique string keys")
	})

	t.Run("size limit", func(t *testing.T) {
		t.Parallel()
		_, err := parseBlock(strings.Repeat("x", maxSpecBytes+1))
		require.ErrorContains(t, err, "256 KiB")
	})

	t.Run("multiple documents", func(t *testing.T) {
		t.Parallel()
		_, err := parseBlock(example + "---\n" + example)
		require.ErrorContains(t, err, "exactly one specification document")
	})

	t.Run("invalid UTF-8", func(t *testing.T) {
		t.Parallel()
		_, err := parseBlock(example + "#\xff\n")
		require.ErrorContains(t, err, "UTF-8")
	})

	t.Run("nesting limit", func(t *testing.T) {
		t.Parallel()
		nested := strings.Repeat("[", maxDepth+1) + "0" + strings.Repeat("]", maxDepth+1)
		_, err := parseBlock(example + "x-nested: " + nested + "\n")
		require.ErrorContains(t, err, "nesting or node limit")
	})

	t.Run("node limit", func(t *testing.T) {
		t.Parallel()
		_, err := parseBlock(example + "x-many: [" + strings.Repeat("0,", maxNodes) + "0]\n")
		require.ErrorContains(t, err, "nesting or node limit")
	})
}

func TestTransform(t *testing.T) {
	t.Parallel()

	t.Run("multiple blocks and safe fallback", func(t *testing.T) {
		t.Parallel()
		source := strings.Replace(example, "Example API", "'<script>alert(1)</script>'", 1)
		fence := `<pre><code class="language-openapi">` + html.EscapeString(source) + `</code></pre>`
		result, err := transformWith(fence + `<p>Between</p>` + fence)
		require.NoError(t, err)
		assert.Equal(t, 2, strings.Count(result, `data-kumbuka-plugin="me.kumbuka.openapi"`))
		assert.Contains(t, result, `Health check`)
		assert.Contains(t, result, `&lt;script&gt;alert(1)&lt;/script&gt;`)
		assert.NotContains(t, result, `<script>`)
		assert.Contains(t, result, base64.StdEncoding.EncodeToString([]byte(source)))
		assert.Contains(t, result, `data-kumbuka-download="openapi.yaml"`)
	})

	t.Run("ordinary code unchanged", func(t *testing.T) {
		t.Parallel()
		source := `<pre><code class="language-go">package main</code></pre>`
		result, err := transformWith(source)
		require.NoError(t, err)
		assert.Equal(t, source, result)
	})
}
