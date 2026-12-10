package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"maps"
	"slices"
	"strings"
)

// operation describes a single operation in the printable overview.
type operation struct {
	// method is the HTTP method.
	method string
	// path is the operation's path template.
	path string
	// summary is the optional operation summary.
	summary string
}

// methods enumerates the HTTP methods defined by OpenAPI Path Items.
var methods = []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"}

// operations extracts deterministic endpoint rows and validates basic Path Item shapes.
func operations(document map[string]any) ([]operation, error) {
	paths, _ := document["paths"].(map[string]any)
	var result []operation
	for _, path := range slices.Sorted(maps.Keys(paths)) {
		if strings.HasPrefix(path, "x-") {
			continue
		}
		item, ok := paths[path].(map[string]any)
		if !ok || !strings.HasPrefix(path, "/") {
			return nil, fmt.Errorf("invalid Path Item %q", path)
		}
		for _, method := range methods {
			value, exists := item[method]
			if !exists {
				continue
			}
			details, ok := value.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("invalid operation %s %s", method, path)
			}
			if responses, ok := details["responses"].(map[string]any); !ok || len(responses) == 0 {
				return nil, fmt.Errorf("operation %s %s requires responses", method, path)
			}
			summary, _ := details["summary"].(string)
			result = append(result, operation{method: strings.ToUpper(method), path: path, summary: summary})
			if len(result) > maxOperations {
				return nil, errors.New("too many API operations")
			}
		}
	}
	return result, nil
}

// renderFallback constructs sanitized, useful HTML and carries the canonical renderer input as passive text.
func renderFallback(spec specification) string {
	info := spec.document["info"].(map[string]any)
	title := info["title"].(string)
	version := info["version"].(string)
	description, _ := info["description"].(string)
	endpoints, _ := operations(spec.document)

	var output strings.Builder
	output.WriteString(`<div class="kumbuka-plugin-block" data-kumbuka-plugin="me.kumbuka.openapi" data-kumbuka-module="reference" data-kumbuka-input="html" data-kumbuka-theme-sensitive><div data-kumbuka-fallback class="openapi-fallback">`)
	fmt.Fprintf(&output, `<p><strong>%s</strong> · API version %s</p>`, html.EscapeString(title), html.EscapeString(version))
	if description != "" {
		fmt.Fprintf(&output, `<p>%s</p>`, html.EscapeString(description))
	}
	output.WriteString(`<table><thead><tr><th>Method</th><th>Endpoint</th><th>Summary</th></tr></thead><tbody>`)
	for _, endpoint := range endpoints {
		fmt.Fprintf(&output, `<tr><td><code>%s</code></td><td><code>%s</code></td><td>%s</td></tr>`, endpoint.method, html.EscapeString(endpoint.path), html.EscapeString(endpoint.summary))
	}
	output.WriteString(`</tbody></table>`)
	// The parent download contains the specification supplied to the renderer.
	// The transport payload lives in an inert attribute so it is neither printed nor indexed.
	fmt.Fprintf(&output, `<span class="openapi-source" data-kumbuka-payload="%s"></span></div>`, base64.StdEncoding.EncodeToString(spec.canonical))
	filename := "openapi.yaml"
	if json.Valid(bytes.TrimSpace(spec.original)) {
		filename = "openapi.json"
	}
	fmt.Fprintf(&output, `<button type="button" hidden data-kumbuka-download="%s" data-kumbuka-payload="%s">Download original specification</button></div>`, filename, base64.StdEncoding.EncodeToString(spec.original))
	return output.String()
}
