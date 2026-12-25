package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"mathtrainer/internal/ai"
	"mathtrainer/internal/automation"
	"mathtrainer/internal/config"
	"mathtrainer/internal/db"
)

// covers: A1
func TestCapabilitiesMatchLearningRoutes(t *testing.T) {
	t.Parallel()

	database, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { database.Close() })

	engine := gin.New()
	registerLearningRoutes(engine, database, ai.NewChain(nil), config.ReadingConfig{})

	var routes []string
	for _, route := range engine.Routes() {
		segments := strings.Split(route.Path, "/")
		for i, segment := range segments {
			if name, ok := strings.CutPrefix(segment, ":"); ok {
				segments[i] = "{" + name + "}"
			}
		}
		routes = append(routes, route.Method+" "+strings.Join(segments, "/"))
	}

	// An operation may be listed under more than one capability.
	var advertised []string
	for _, capability := range automation.Capabilities() {
		advertised = append(advertised, capability.Operations...)
	}

	if missing := without(routes, advertised); len(missing) > 0 {
		t.Errorf("routes missing from the capability index:\n%s", strings.Join(missing, "\n"))
	}
	if unknown := without(advertised, routes); len(unknown) > 0 {
		t.Errorf("advertised operations that are not routes:\n%s", strings.Join(unknown, "\n"))
	}
}

// without returns the sorted, distinct entries of from that are not in exclude.
func without(from, exclude []string) []string {
	var rest []string
	for _, entry := range from {
		if !slices.Contains(exclude, entry) {
			rest = append(rest, entry)
		}
	}
	slices.Sort(rest)
	return slices.Compact(rest)
}
