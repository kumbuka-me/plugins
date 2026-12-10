package main

import (
	"encoding/base64"
	"net/http"
	"testing"

	sdk "github.com/kumbuka-me/sdk"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRepositorySourceReturnsRawCachedText verifies source resolution does not render or expand file contents.
func TestRepositorySourceReturnsRawCachedText(t *testing.T) {
	resetExternalFileCache()
	t.Cleanup(resetExternalFileCache)

	const content = "openapi: 3.0.3\n# {{include:private}}\n<script>literal</script>\n"
	calls := 0
	resources := func(resource, key string) (sdk.PluginResourceRecord, error) {
		require.Equal(t, "sources", resource)
		require.Equal(t, "resolver-fixture", key)
		return sdk.PluginResourceRecord{Key: key, Values: map[string]string{
			"provider": "github", "endpoint": "https://api.github.com", "repository": "example/api", "ref": "main", "enabled": "true", "insecure_skip_verify": "false",
		}}, nil
	}
	fetch := func(request sdk.HTTPRequest) (sdk.HTTPResponse, error) {
		calls++
		require.Equal(t, "https://api.github.com/repos/example/api/contents/spec/openapi.yaml?ref=main", request.URL)
		return sdk.HTTPResponse{StatusCode: http.StatusOK, Body: []byte(`{"type":"file","encoding":"base64","size":` + stringInt(len(content)) + `,"content":"` + base64.StdEncoding.EncodeToString([]byte(content)) + `"}`)}, nil
	}
	for range 2 {
		actual, err := resolveRepositorySource("resolver-fixture/spec/openapi.yaml", resources, nil, fetch)
		require.NoError(t, err)
		assert.Equal(t, content, actual)
	}
	assert.Equal(t, 1, calls)
}

// TestRepositorySourceRejectsInvalidReferences ensures invalid paths cannot reach resources or HTTP.
func TestRepositorySourceRejectsInvalidReferences(t *testing.T) {
	for _, reference := range []string{"", "missing-path", "/spec.yaml", "repo/../secret", "repo/a/../../secret"} {
		t.Run(reference, func(t *testing.T) {
			_, err := resolveRepositorySource(reference, func(string, string) (sdk.PluginResourceRecord, error) {
				t.Fatal("invalid reference read resources")
				return sdk.PluginResourceRecord{}, nil
			}, nil, func(sdk.HTTPRequest) (sdk.HTTPResponse, error) {
				t.Fatal("invalid reference fetched data")
				return sdk.HTTPResponse{}, nil
			})
			require.Error(t, err)
		})
	}
}

// TestRepositorySourceRejectsDisabledConnection ensures disabling a connection also blocks source fences.
func TestRepositorySourceRejectsDisabledConnection(t *testing.T) {
	_, err := resolveRepositorySource("disabled/spec.yaml", func(_, key string) (sdk.PluginResourceRecord, error) {
		return sdk.PluginResourceRecord{Key: key, Values: map[string]string{"enabled": "false"}}, nil
	}, nil, func(sdk.HTTPRequest) (sdk.HTTPResponse, error) {
		t.Fatal("disabled connection fetched data")
		return sdk.HTTPResponse{}, nil
	})
	require.Error(t, err)
}
