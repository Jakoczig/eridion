package desktop

import _ "embed"

// The approved ERIDION emblem (resources/branding): the 256 px application
// icon and the 64 px tray icon, unmodified.
var (
	//go:embed branding/eridion-256.png
	appIcon []byte
	//go:embed branding/eridion-64.png
	trayIcon []byte
)
