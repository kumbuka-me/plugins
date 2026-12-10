package main

import (
	"fmt"
	"strings"

	"github.com/kumbuka-me/plugins/internal/htmlutil"
	sdk "github.com/kumbuka-me/sdk"
	xhtml "golang.org/x/net/html"
)

// main provides the plugin executable entry point.
func main() {}

// init registers the OpenAPI fence postprocessor.
func init() { sdk.RegisterModule("fences", transform) }

// transform handles the declared render module without granting guest filesystem access.
func transform(request sdk.RenderRequest) sdk.RenderResult {
	if request.Module != "fences" || request.Stage != "postprocess" {
		return sdk.RenderResult{Error: "unsupported OpenAPI render request"}
	}
	result, err := transformWith(request.Source)
	if err != nil {
		return sdk.Failure(err)
	}
	return sdk.Text(result)
}

// transformWith replaces only genuine OpenAPI code fences in intermediate HTML.
func transformWith(source string) (string, error) {
	if !strings.Contains(source, "language-openapi") {
		return source, nil
	}
	root, err := htmlutil.ParseFragment(source)
	if err != nil {
		return "", err
	}
	for _, fence := range findFences(root) {
		code := fence.FirstChild
		var source string
		if code.FirstChild != nil {
			source = code.FirstChild.Data
		}
		spec, err := parseBlock(source)
		if err != nil {
			return "", fmt.Errorf("OpenAPI: %w", err)
		}
		fallback := renderFallback(spec)
		if len(fallback) > maxPayloadBytes {
			return "", fmt.Errorf("OpenAPI: generated fallback exceeds browser input limit")
		}
		replacement, err := htmlutil.ParseFragment(fallback)
		if err != nil {
			return "", err
		}
		parent := fence.Parent
		for replacement.FirstChild != nil {
			child := replacement.FirstChild
			replacement.RemoveChild(child)
			parent.InsertBefore(child, fence)
		}
		parent.RemoveChild(fence)
	}
	return htmlutil.RenderChildren(root)
}

// findFences locates plain Goldmark code blocks without matching escaped HTML examples.
func findFences(root *xhtml.Node) []*xhtml.Node {
	var fences []*xhtml.Node
	for node := root.FirstChild; node != nil; node = node.NextSibling {
		if isOpenAPIFence(node) {
			fences = append(fences, node)
			continue
		}
		fences = append(fences, findFences(node)...)
	}
	return fences
}

// isOpenAPIFence identifies a plain fenced code node emitted by the Markdown renderer.
func isOpenAPIFence(node *xhtml.Node) bool {
	if node.Type != xhtml.ElementNode || node.Data != "pre" {
		return false
	}
	code := node.FirstChild
	if code == nil || code.Type != xhtml.ElementNode || code.Data != "code" || code.NextSibling != nil {
		return false
	}
	if htmlutil.Attribute(code, "class") != "language-openapi" {
		return false
	}
	return code.FirstChild == nil || (code.FirstChild.Type == xhtml.TextNode && code.FirstChild.NextSibling == nil)
}
