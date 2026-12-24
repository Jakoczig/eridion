//go:build !windows && !linux

package webapp

import "context"

func runLegacyMedia(context.Context, string, string) (any, error) {
	return map[string]any{"supported": false, "available": false, "current": nil, "sessions": []any{}}, nil
}
