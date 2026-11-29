package webapp

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unicode/utf16"
)

//go:embed legacy_media.ps1
var legacyMediaScript string

func runLegacyMedia(ctx context.Context, action string) (any, error) {
	if action != "get" && !legacyMediaActions[action] {
		return nil, errors.New("Unsupported media transport action")
	}
	root := os.Getenv("SystemRoot")
	if !filepath.IsAbs(root) {
		return nil, errors.New("Windows media runtime unavailable")
	}
	powershell := filepath.Join(root, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	// The wrapper embeds only the constant program and a validated enum.
	source := "& {\n" + legacyMediaScript + "\n} -Action '" + action + "'"
	codes := utf16.Encode([]rune(source))
	data := make([]byte, len(codes)*2)
	for i, c := range codes {
		binary.LittleEndian.PutUint16(data[2*i:], c)
	}
	cmd := exec.CommandContext(ctx, powershell, "-NoProfile", "-NonInteractive", "-EncodedCommand", base64.StdEncoding.EncodeToString(data))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Stderr = io.Discard
	pipe, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return nil, errors.New("Windows media runtime unavailable")
	}
	const maxOutput = 256 << 10
	raw, readErr := io.ReadAll(io.LimitReader(pipe, maxOutput+1))
	if len(raw) > maxOutput {
		_ = cmd.Process.Kill()
	}
	if e := cmd.Wait(); e != nil || readErr != nil || len(raw) > maxOutput {
		return nil, errors.New("Windows media request failed")
	}
	var state struct {
		Supported bool              `json:"supported"`
		Available bool              `json:"available"`
		Current   json.RawMessage   `json:"current"`
		Sessions  []json.RawMessage `json:"sessions"`
	}
	if json.Unmarshal(bytes.TrimSpace(raw), &state) != nil {
		return nil, errors.New("Windows media response unavailable")
	}
	return state, nil
}
