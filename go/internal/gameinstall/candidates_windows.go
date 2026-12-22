package gameinstall

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

func registryString(root registry.Key, path, name string, access uint32) string {
	key, err := registry.OpenKey(root, path, registry.QUERY_VALUE|access)
	if err != nil {
		return ""
	}
	defer key.Close()
	v, _, _ := key.GetStringValue(name)
	return strings.Trim(v, `"`)
}

// Candidates: Steam, Epic Games and the Frontier launcher.
func Candidates() ([]Candidate, error) {
	programs := []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles")}
	var roots []string
	for _, root := range []string{
		registryString(registry.LOCAL_MACHINE, `SOFTWARE\Valve\Steam`, "InstallPath", registry.WOW64_32KEY),
		filepath.FromSlash(registryString(registry.CURRENT_USER, `Software\Valve\Steam`, "SteamPath", 0)),
	} {
		if filepath.IsAbs(root) {
			roots = append(roots, root)
		}
	}
	for _, dir := range programs {
		if filepath.IsAbs(dir) {
			roots = append(roots, filepath.Join(dir, "Steam"))
		}
	}
	out, steamErr := steamCandidates(roots)
	var epicErr error
	if data := os.Getenv("ProgramData"); filepath.IsAbs(data) {
		var epic []Candidate
		epic, epicErr = epicCandidates(filepath.Join(data, "Epic", "EpicGamesLauncher", "Data", "Manifests"))
		out = append(out, epic...)
	}
	for _, dir := range programs {
		if filepath.IsAbs(dir) {
			out = append(out,
				Candidate{filepath.Join(dir, "Epic Games", "EliteDangerous"), "epic"},
				Candidate{filepath.Join(dir, "Frontier", "EDLaunch"), "frontier"},
				Candidate{filepath.Join(dir, "Frontier"), "frontier"})
		}
	}
	// The Frontier launcher keeps its products here unless told otherwise.
	if local := os.Getenv("LOCALAPPDATA"); filepath.IsAbs(local) {
		out = append(out, Candidate{filepath.Join(local, "Frontier_Developments"), "frontier"})
	}
	return append(out, uninstallCandidates()...), errors.Join(steamErr, epicErr)
}

// uninstallCandidates: folders registered by an "Elite Dangerous" installer.
func uninstallCandidates() []Candidate {
	const path = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`
	var out []Candidate
	for _, view := range []struct {
		root   registry.Key
		access uint32
	}{{registry.LOCAL_MACHINE, registry.WOW64_32KEY}, {registry.LOCAL_MACHINE, registry.WOW64_64KEY}, {registry.CURRENT_USER, 0}} {
		key, err := registry.OpenKey(view.root, path, registry.ENUMERATE_SUB_KEYS|view.access)
		if err != nil {
			continue
		}
		names, _ := key.ReadSubKeyNames(4096)
		key.Close()
		for _, name := range names {
			if !strings.Contains(strings.ToLower(registryString(view.root, path+`\`+name, "DisplayName", view.access)), "elite dangerous") {
				continue
			}
			if dir := registryString(view.root, path+`\`+name, "InstallLocation", view.access); filepath.IsAbs(dir) {
				out = append(out, Candidate{dir, "frontier"})
			}
		}
	}
	return out
}
