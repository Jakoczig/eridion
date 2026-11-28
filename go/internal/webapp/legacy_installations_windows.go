package webapp

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/sys/windows/registry"
)

var steamLibraryLine = regexp.MustCompile(`(?mi)^\s*"(?:path|[0-9]+)"\s+"([A-Z]:[^"\r\n]+)"\s*$`)

func legacyGameInstallations() []string {
	var installations []string
	appendSteam := func(root string) {
		if !filepath.IsAbs(root) || strings.HasPrefix(root, `\\`) {
			return
		}
		installations = append(installations, filepath.Join(root, "steamapps", "common", "Elite Dangerous"))
		dir, err := os.OpenRoot(filepath.Join(root, "steamapps"))
		if err != nil {
			return
		}
		defer dir.Close()
		vdf, _ := readLegacyPreset(dir, "libraryfolders.vdf", 512<<10)
		for _, m := range steamLibraryLine.FindAllStringSubmatch(string(vdf), 32) {
			lib := strings.ReplaceAll(m[1], `\\`, `\`)
			installations = append(installations, filepath.Join(lib, "steamapps", "common", "Elite Dangerous"))
		}
	}
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Valve\Steam`, registry.QUERY_VALUE|registry.WOW64_32KEY)
	if err == nil {
		root, _, _ := key.GetStringValue("InstallPath")
		key.Close()
		appendSteam(root)
	}
	for _, dir := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles")} {
		if filepath.IsAbs(dir) {
			appendSteam(filepath.Join(dir, "Steam"))
			installations = append(installations, filepath.Join(dir, "Epic Games", "EliteDangerous"))
		}
	}
	installations = append(installations, `D:\Steam\steamapps\common\Elite Dangerous`, `D:\SteamLibrary\steamapps\common\Elite Dangerous`)
	return installations
}
