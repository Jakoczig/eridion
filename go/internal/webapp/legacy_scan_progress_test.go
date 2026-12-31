package webapp

import (
	"reflect"
	"testing"
)

// H-01: the game logs the third sample as a second Sample and writes Analyse
// separately. The original three-pip list never shows more than three.
func TestLegacyScanProgressSequences(t *testing.T) {
	step := func(kind, at string) map[string]any { return map[string]any{"scanType": kind, "timestamp": at} }
	newestFirst := func(steps ...map[string]any) []map[string]any {
		out := make([]map[string]any, len(steps))
		for i := range steps {
			out[len(steps)-1-i] = steps[i]
		}
		return out
	}
	kinds := func(progress []map[string]any) []string {
		out := []string{}
		for _, p := range progress {
			out = append(out, p["scanType"].(string))
		}
		return out
	}
	for _, tc := range []struct {
		name  string
		steps []map[string]any
		want  []string
	}{
		{"log", []map[string]any{step("Log", "1")}, []string{"Log"}},
		{"two samples", []map[string]any{step("Log", "1"), step("Sample", "2")}, []string{"Log", "Sample"}},
		{"third sample", []map[string]any{step("Log", "1"), step("Sample", "2"), step("Sample", "3")}, []string{"Log", "Sample", "Sample"}},
		{"four events", []map[string]any{step("Log", "1"), step("Sample", "2"), step("Sample", "3"), step("Analyse", "4")}, []string{"Log", "Sample", "Analyse"}},
		{"three events", []map[string]any{step("Log", "1"), step("Sample", "2"), step("Analyse", "3")}, []string{"Log", "Sample", "Analyse"}},
		{"no Log", []map[string]any{step("Sample", "1"), step("Sample", "2")}, []string{}},
		{"Analyse without sample", []map[string]any{step("Log", "1"), step("Analyse", "2")}, []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := kinds(legacyScanProgress(newestFirst(tc.steps...)))
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
	if p := legacyScanProgress(newestFirst(step("Log", "1"), step("Sample", "2"), step("Sample", "3"), step("Analyse", "4"))); p[2]["timestamp"] != "4" {
		t.Fatalf("Analyse timestamp not kept: %v", p)
	}
}
