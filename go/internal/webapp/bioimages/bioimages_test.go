package bioimages

import (
	"bytes"
	"os"
	"testing"
)

func TestCopyMatchesPinnedOriginal(t *testing.T) {
	original, err := os.ReadFile("../../../../src/service/lib/codex-images.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(original, raw) {
		t.Fatal("codex-images.json differs from src/service/lib/codex-images.json")
	}
}

func TestURLPrefersVariantThenSpeciesThenGenus(t *testing.T) {
	variant := URL("Stratum Laminamus - Turquoise", "Stratum Laminamus", "Stratum")
	if variant == "" {
		t.Fatal("variant image missing")
	}
	if species := URL("Stratum Laminamus - Unknown colour", "Stratum Laminamus", "Stratum"); species == "" {
		t.Fatal("species fallback missing")
	}
	if genus := URL("", "Stratum Nonexistent", "Stratum"); genus == "" {
		t.Fatal("genus fallback missing")
	}
	if none := URL("", "Fixture Nothing", "Fixture"); none != "" {
		t.Fatalf("invented image %q", none)
	}
}
