package main

import (
	"testing"
	"testing/fstest"
)

func TestCanonicalFrontendRequiresPinnedProvenance(t *testing.T) {
	if canonicalFrontend(nil) {
		t.Fatal("missing assets cannot select a frontend")
	}
	assets := fstest.MapFS{}
	if canonicalFrontend(assets) {
		t.Fatal("reference assets selected the canonical frontend transport")
	}
	assets["canonical-frontend.txt"] = &fstest.MapFile{Data: []byte("unverified\n")}
	if canonicalFrontend(assets) {
		t.Fatal("unexpected frontend provenance accepted")
	}
	assets["canonical-frontend.txt"].Data = []byte("06a69635623c5bfacff51785a33fbb5f09948c9d\n")
	if !canonicalFrontend(assets) {
		t.Fatal("canonical frontend transport not selected")
	}
}
