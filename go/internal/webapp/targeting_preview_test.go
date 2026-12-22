package webapp

import (
	"maps"
	"strings"
	"testing"
)

// 22 December (first-launch round): the owner sees the exact changes before
// they are written, and only those changes are written.
func TestTargetingPreviewIsExactAndWritesNothing(t *testing.T) {
	r := newTargetingRig(t, "custom", "Custom.4.2.binds")
	before, storage := files(t, r.custom), files(t, r.storage)
	v := r.s.previewTargeting()
	if v.State != "changes" || v.Preset != "Custom" || v.Copy != "" || v.Digest == "" || v.Running {
		t.Fatalf("%+v", v)
	}
	want := map[string]string{"UI Panel Up": "Up arrow", "UI Panel Down": "Down arrow", "UI Panel Left": "Left arrow", "UI Panel Right": "Right arrow"}
	if len(v.Changes) != len(want) {
		t.Fatalf("changes: %+v", v.Changes)
	}
	for _, c := range v.Changes {
		if !strings.EqualFold(want[c.Control], c.After) || c.Before != "" || c.Slot != "Secondary" {
			t.Fatalf("change: %+v", c)
		}
	}
	if !maps.Equal(before, files(t, r.custom)) || !maps.Equal(storage, files(t, r.storage)) {
		t.Fatal("the preview wrote something")
	}
	// Applying it changes exactly those controls.
	if view, err := r.s.setupTargeting(v.Digest); err != nil || !view.Ready {
		t.Fatalf("%+v %v", view, err)
	}
	old, now := controlsOf(t, []byte(before["Custom.4.2.binds"])), controlsOf(t, r.read(r.custom, "Custom.4.2.binds"))
	for name := range now {
		a1, a2 := slotKey(old[name])
		b1, b2 := slotKey(now[name])
		if (a1 != b1 || a2 != b2) != uiArrowElements()[name] {
			t.Errorf("%s: %s/%s to %s/%s", name, a1, a2, b1, b2)
		}
	}
	if v := r.s.previewTargeting(); v.State != "compatible" || len(v.Changes) != 0 || v.Digest != "" {
		t.Fatalf("after the setup: %+v", v)
	}
}

// Bindings that changed after the preview are not written over.
func TestTargetingPreviewGoesStale(t *testing.T) {
	r := newTargetingRig(t, "custom", "Custom.4.2.binds")
	v := r.s.previewTargeting()
	r.editFile(r.custom, "Custom.4.2.binds", func(raw []byte) []byte {
		return setControl(t, raw, "ShipSpotLightToggle", "Keyboard:Key_J", "")
	})
	before := files(t, r.custom)
	if _, err := r.s.setupTargeting(v.Digest); err == nil || !strings.Contains(err.Error(), "changed since the preview") {
		t.Fatalf("stale preview applied: %v", err)
	}
	if !maps.Equal(before, files(t, r.custom)) {
		t.Fatal("written")
	}
	if _, err := r.s.setupTargeting(r.s.previewTargeting().Digest); err != nil {
		t.Fatalf("the new preview: %v", err)
	}
}

func TestTargetingPreviewStates(t *testing.T) {
	r := newTargetingRig(t, "custom", "Custom.4.2.binds")
	r.running = true
	if v := r.s.previewTargeting(); v.State != "changes" || !v.Running {
		t.Fatalf("game running: %+v", v)
	}
	r.running = false
	r.editFile(r.custom, "Custom.4.2.binds", func(raw []byte) []byte {
		return setControl(t, raw, "CamPitchUp", "Keyboard:Key_UpArrow", "")
	})
	if v := r.s.previewTargeting(); v.State != "conflict" || !strings.Contains(v.Note, "up arrow") {
		t.Fatalf("conflict: %+v", v)
	}
	// A built-in preset: the copy is named.
	b := newTargetingRig(t, "builtin")
	b.editFile(b.builtIn, "KeyboardMouseOnly.binds", stripUIArrows)
	if v := b.s.previewTargeting(); v.State != "changes" || v.Copy != derivedPresetName {
		t.Fatalf("built-in preset: %+v", v)
	}
	u := newTargetingRig(t, "custom")
	if v := u.s.previewTargeting(); v.State != "unread" || v.Note == "" {
		t.Fatalf("missing preset file: %+v", v)
	}
	u.s.targeting.running = nil
	if v := u.s.previewTargeting(); v.State != "unavailable" {
		t.Fatalf("not supported here: %+v", v)
	}
}
