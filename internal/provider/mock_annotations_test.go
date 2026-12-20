package provider

import (
	"strings"

	"github.com/amrutp24/terraform-provider-fireworks/internal/client"
)

// mockSystemAnnotation stands in for an annotation Fireworks sets itself. The
// provider must ignore it rather than report drift.
const mockSystemAnnotation = "fireworks.ai/managed-by"

// nonCustomAnnotation returns the first key the real API would reject.
func nonCustomAnnotation(a *map[string]string) string {
	if a == nil {
		return ""
	}
	for k := range *a {
		if !strings.HasPrefix(k, client.CustomAnnotationPrefix) {
			return k
		}
	}
	return ""
}

// withSystemAnnotation returns the customer annotations plus the system one,
// keeping any system annotations the deployment already had.
func withSystemAnnotation(custom, existing *map[string]string) *map[string]string {
	out := map[string]string{mockSystemAnnotation: "mock"}
	if existing != nil {
		for k, v := range *existing {
			if !strings.HasPrefix(k, client.CustomAnnotationPrefix) {
				out[k] = v
			}
		}
	}
	if custom != nil {
		for k, v := range *custom {
			out[k] = v
		}
	}
	return &out
}
