package webapp

import (
	"context"
	"errors"
	"os"
	"strings"

	"github.com/godbus/dbus/v5"
)

const playerInterface = "org.mpris.MediaPlayer2.Player"

func runLegacyMedia(ctx context.Context, action, expected string) (any, error) {
	state := map[string]any{"supported": false, "available": false, "current": nil, "sessions": []any{}}
	address := os.Getenv("DBUS_SESSION_BUS_ADDRESS")
	if !strings.HasPrefix(address, "unix:") || strings.Contains(address, ";") {
		return state, nil
	}
	bus, err := dbus.Connect(address, dbus.WithContext(ctx))
	if err != nil {
		return state, nil
	}
	defer bus.Close()
	state["supported"] = true
	var names []string
	if err := bus.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.ListNames", 0).Store(&names); err != nil {
		return state, nil
	}
	player := ""
	for _, name := range names {
		if !strings.HasPrefix(name, "org.mpris.MediaPlayer2.") || name == "org.mpris.MediaPlayer2.playerctld" {
			continue
		}
		if player != "" {
			player = ""
			break
		}
		player = name
	}
	if player == "" {
		if action != "get" {
			return nil, errors.New("No unambiguous media player")
		}
		return state, nil
	}
	// Bind to this unique D-Bus connection so a replacement cannot inherit the action.
	var owner string
	if err := bus.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.GetNameOwner", 0, player).Store(&owner); err != nil {
		return nil, errors.New("Media player disconnected")
	}
	// A press acts only on the exact player connection the pressing display
	// was shown (AUD-06, re-audit M1): name and unique owner must match.
	if action != "get" && strings.TrimPrefix(player, "org.mpris.MediaPlayer2.")+"\x00"+owner != expected {
		return nil, errLegacyMediaChanged
	}
	object := bus.Object(owner, "/org/mpris/MediaPlayer2")
	if action != "get" {
		method := map[string]string{"playPause": "PlayPause", "play": "Play", "pause": "Pause", "next": "Next", "previous": "Previous"}[action]
		if method == "" || object.CallWithContext(ctx, playerInterface+"."+method, 0).Err != nil {
			return nil, errors.New("Media action unavailable")
		}
	}
	var props map[string]dbus.Variant
	if err := object.CallWithContext(ctx, "org.freedesktop.DBus.Properties.GetAll", 0, playerInterface).Store(&props); err != nil {
		return state, nil
	}
	metadata, _ := props["Metadata"].Value().(map[string]dbus.Variant)
	title, _ := metadata["xesam:title"].Value().(string)
	artists, _ := metadata["xesam:artist"].Value().([]string)
	album, _ := metadata["xesam:album"].Value().(string)
	position, _ := props["Position"].Value().(int64)
	duration, _ := metadata["mpris:length"].Value().(int64)
	canControl, _ := props["CanControl"].Value().(bool)
	controls := map[string]bool{}
	for key, field := range map[string]string{"canPlay": "CanPlay", "canPause": "CanPause", "canNext": "CanGoNext", "canPrevious": "CanGoPrevious"} {
		allowed, _ := props[field].Value().(bool)
		controls[key] = canControl && allowed
	}
	current := map[string]any{
		"appName": strings.TrimPrefix(player, "org.mpris.MediaPlayer2."), "busOwner": owner,
		"title": title, "artist": strings.Join(artists, ", "), "album": album,
		"playbackStatus": props["PlaybackStatus"].Value(), "controls": controls,
		"timeline": map[string]float64{"positionSeconds": float64(max(0, position)) / 1e6, "endSeconds": float64(max(0, duration)) / 1e6},
	}
	state["current"], state["available"] = current, true
	return state, nil
}
