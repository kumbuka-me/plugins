package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

const (
	// maxSpecBytes bounds both original and normalized specification content.
	maxSpecBytes = 256 << 10
	// maxDepth bounds nesting in the JSON-compatible YAML document.
	maxDepth = 64
	// maxNodes bounds the number of parsed YAML nodes.
	maxNodes = 25000
	// maxOperations bounds the number of operation rows in the fallback.
	maxOperations = 1000
	// maxPayloadBytes keeps the complete fallback below the browser transport limit.
	maxPayloadBytes = 750000
)

// specification holds the validated document and original renderer input.
type specification struct {
	// document is the JSON-compatible OpenAPI object.
	document map[string]any
	// canonical is the normalized JSON sent to Scalar.
	canonical []byte
	// original is the exact inline or file specification.
	original []byte
}

// parseBlock validates the literal specification supplied by the Markdown pipeline.
func parseBlock(source string) (specification, error) {
	original := []byte(source)
	document, err := decodeDocument(original)
	if err != nil {
		return specification{}, err
	}

	if err := validateDocument(document); err != nil {
		return specification{}, err
	}
	canonical, err := json.Marshal(document)
	if err != nil {
		return specification{}, fmt.Errorf("normalize specification: %w", err)
	}
	if len(canonical) > maxSpecBytes {
		return specification{}, errors.New("normalized specification exceeds size limit")
	}
	return specification{document: document, canonical: canonical, original: original}, nil
}

// decodeDocument parses one bounded JSON or YAML object and rejects ambiguous YAML constructs.
func decodeDocument(data []byte) (map[string]any, error) {
	if len(data) == 0 || len(data) > maxSpecBytes || !utf8.Valid(data) {
		return nil, errors.New("specification must be non-empty UTF-8 and at most 256 KiB")
	}
	trimmed := bytes.TrimSpace(data)
	if bytes.HasPrefix(trimmed, []byte("{")) && !json.Valid(trimmed) {
		return nil, errors.New("invalid JSON specification")
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	var node yaml.Node
	if err := decoder.Decode(&node); err != nil {
		return nil, errors.New("invalid YAML or JSON specification")
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, errors.New("expected exactly one specification document")
	}
	if len(node.Content) != 1 || node.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("specification must be an object")
	}
	nodes := 0
	if err := validateYAMLNode(&node, 0, &nodes); err != nil {
		return nil, err
	}
	var document map[string]any
	if err := node.Decode(&document); err != nil {
		return nil, errors.New("invalid JSON-compatible specification")
	}
	return document, nil
}

// validateYAMLNode bounds parsing and rejects aliases, duplicate keys and non-JSON tags.
func validateYAMLNode(node *yaml.Node, depth int, nodes *int) error {
	*nodes = *nodes + 1
	if depth > maxDepth || *nodes > maxNodes {
		return errors.New("specification exceeds nesting or node limit")
	}
	if node.Kind == yaml.AliasNode || node.Anchor != "" {
		return errors.New("YAML anchors and aliases are not supported")
	}
	if err := validateYAMLKind(node); err != nil {
		return err
	}
	for _, child := range node.Content {
		if err := validateYAMLNode(child, depth+1, nodes); err != nil {
			return err
		}
	}
	return nil
}

// validateYAMLKind admits only JSON-compatible node types and unique string keys.
func validateYAMLKind(node *yaml.Node) error {
	switch node.Kind {
	case yaml.DocumentNode:
		return nil
	case yaml.MappingNode:
		if node.Tag != "!!map" {
			return errors.New("unsupported YAML mapping tag")
		}
		keys := make(map[string]bool)
		for index := 0; index < len(node.Content); index += 2 {
			key := node.Content[index]
			if key.Kind != yaml.ScalarNode || key.Tag != "!!str" || keys[key.Value] {
				return errors.New("specification requires unique string keys")
			}
			keys[key.Value] = true
		}
	case yaml.SequenceNode:
		if node.Tag != "!!seq" {
			return errors.New("unsupported YAML sequence tag")
		}
	case yaml.ScalarNode:
		switch node.Tag {
		case "!!str", "!!null", "!!bool", "!!int", "!!float":
			return nil
		default:
			return errors.New("unsupported YAML scalar tag; quote non-JSON values")
		}
	default:
		return errors.New("unsupported YAML node")
	}
	return nil
}

// validateDocument checks the core OpenAPI envelope and prevents external resolution.
func validateDocument(document map[string]any) error {
	version, _ := document["openapi"].(string)
	if !supportedVersion(version) {
		return errors.New("only OpenAPI 3.0.x and 3.1.x are supported")
	}
	info, ok := document["info"].(map[string]any)
	if !ok || !nonEmptyString(info["title"]) || !nonEmptyString(info["version"]) {
		return errors.New("info.title and info.version must be non-empty strings")
	}
	paths, hasPaths := document["paths"]
	if hasPaths {
		if _, ok := paths.(map[string]any); !ok {
			return errors.New("paths must be an object")
		}
	}
	if !hasPaths && (strings.HasPrefix(version, "3.0.") || (document["components"] == nil && document["webhooks"] == nil)) {
		return errors.New("specification is missing paths, components or webhooks")
	}
	if err := validateReferences(document); err != nil {
		return err
	}
	_, err := operations(document)
	return err
}

// supportedVersion recognizes numeric OpenAPI 3.0 and 3.1 patch versions.
func supportedVersion(version string) bool {
	parts := strings.Split(version, ".")
	if len(parts) != 3 || parts[0] != "3" || (parts[1] != "0" && parts[1] != "1") {
		return false
	}
	patch, err := strconv.ParseUint(parts[2], 10, 32)
	return err == nil && strconv.FormatUint(patch, 10) == parts[2]
}

// nonEmptyString checks required string fields without coercing other JSON values.
func nonEmptyString(value any) bool {
	text, ok := value.(string)
	return ok && strings.TrimSpace(text) != ""
}

// validateReferences rejects external reference forms, including JSON Schema base-URI changes.
func validateReferences(value any) error {
	switch value := value.(type) {
	case map[string]any:
		for key, child := range value {
			switch key {
			case "$ref", "$dynamicRef", "$recursiveRef", "operationRef":
				reference, ok := child.(string)
				if !ok || !strings.HasPrefix(reference, "#") {
					return errors.New("external references are not supported")
				}
			case "$id", "externalValue":
				return fmt.Errorf("%s is not supported in offline specifications", key)
			}
			if err := validateReferences(child); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range value {
			if err := validateReferences(child); err != nil {
				return err
			}
		}
	}
	return nil
}
