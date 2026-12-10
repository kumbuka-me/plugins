package main

import (
	"strings"
	"time"
)

// resolveRepositorySource reuses configured connections and the existing bounded provider cache.
func resolveRepositorySource(reference string, resources resourceReader, settings settingsReader, httpDo httpDoer) (string, error) {
	name, path, ok := strings.Cut(reference, "/")
	if !ok || name == "" || len(name) > 128 || !validPath(path) {
		return "", errUnavailable
	}
	connection, err := loadSource(name, resources)
	if err != nil {
		return "", errUnavailable
	}
	return cachedFile(name, connection, path, loadCacheTTL(settings), time.Now().UTC(), httpDo)
}
