package webapp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/Jakoczig/eridion/go/internal/privatefs"
)

func portraitPNG(t *testing.T, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for x := range 8 {
		for y := range 8 {
			img.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// 12 December: the Commander page shows the selected commander's own
// portrait and profile. After a switch nothing of the previous commander is
// shown, and the account identifier never reaches a display.
func TestCommanderOverviewFollowsTheSelectedCommander(t *testing.T) {
	s := twoCommanderServer(t)
	a, b := portraitPNG(t, color.RGBA{200, 30, 30, 255}), portraitPNG(t, color.RGBA{30, 30, 200, 255})
	for fid, raw := range map[string][]byte{"SYNTHETIC-A": a, "SYNTHETIC-B": b} {
		if err := privatefs.Write(s.profile, "avatar-"+tokenHash(fid)+".png", raw); err != nil {
			t.Fatal(err)
		}
	}
	overview := func() map[string]any {
		t.Helper()
		v, err := s.accountRPC(context.Background(), "getGoCommanderOverview", nil)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(v)
		if strings.Contains(string(raw), "SYNTHETIC-") {
			t.Fatalf("the account identifier reached a display: %s", raw)
		}
		return v.(map[string]any)
	}
	want := func(raw []byte) string { return "data:image/png;base64," + base64.StdEncoding.EncodeToString(raw) }
	if v := overview(); v["avatar"] != want(a) || v["system"] != "Fixture A" {
		t.Fatalf("commander A: %v %v", v["system"], v["avatar"] == want(a))
	}
	raw, _ := json.Marshal(map[string]any{"multiple": true, "selected": "SYNTHETIC-B"})
	if _, err := s.accountRPC(context.Background(), "setGoAccounts", raw); err != nil {
		t.Fatal(err)
	}
	if v := overview(); v["avatar"] != want(b) || v["system"] != "Fixture B" {
		t.Fatalf("commander B: %v, portrait of B %v, of A %v", v["system"], v["avatar"] == want(b), v["avatar"] == want(a))
	}
	// A portrait changed in the launcher is the next one read.
	c := portraitPNG(t, color.RGBA{30, 200, 30, 255})
	if err := privatefs.Write(s.profile, "avatar-"+tokenHash("SYNTHETIC-B")+".png", c); err != nil {
		t.Fatal(err)
	}
	if v := overview(); v["avatar"] != want(c) {
		t.Fatal("the new portrait was not read")
	}
}
