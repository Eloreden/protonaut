package backend

import (
	"os"
	"path/filepath"
)

// ---------------------------------------------------------------------------
// Compat tool attivo per un gioco
//
// Serve a capire se protontricks-launch deve girare con --no-runtime.
// I Proton che non dichiarano un runtime (require_tool_appid nel
// toolmanifest.vdf, es. proton-cachyos-native) fanno passare protontricks dal
// vecchio Steam Runtime "scout" (ubuntu12_32/steam-runtime/run.sh). Da dicembre
// 2026 Steam lo sostituisce con uno stub che non accetta più
// --print-steam-runtime-library-paths, e protontricks muore con
// CalledProcessError. Per questi Proton, compilati per l'host, il runtime è
// comunque inutile: lo disattiviamo.
// ---------------------------------------------------------------------------

// compatToolDirs restituisce le cartelle in cui Steam cerca i compat tool custom.
func (s *Scanner) compatToolDirs() []string {
	dirs := []string{}
	for _, root := range s.steamRoots() {
		dirs = append(dirs, filepath.Join(root, "compatibilitytools.d"))
	}
	return append(dirs,
		"/usr/share/steam/compatibilitytools.d",
		"/usr/local/share/steam/compatibilitytools.d",
	)
}

// activeCompatToolName legge CompatToolMapping in config/config.vdf: prima la
// voce del gioco, poi quella di default ("0").
func (s *Scanner) activeCompatToolName(appId string) string {
	for _, root := range s.steamRoots() {
		data, err := os.ReadFile(filepath.Join(root, "config", "config.vdf"))
		if err != nil {
			continue
		}
		node := parseKV(string(data))
		for _, k := range []string{"InstallConfigStore", "Software", "Valve", "Steam", "CompatToolMapping"} {
			if node = node.GetChild(k); node == nil {
				break
			}
		}
		if node == nil {
			return ""
		}
		for _, id := range []string{appId, "0"} {
			if m := node.GetChild(id); m != nil {
				if name, ok := m.Get("name"); ok && name != "" {
					return name
				}
			}
		}
		return ""
	}
	return ""
}

// findCompatToolDir cerca la cartella di installazione del compat tool custom
// con il nome indicato. "" se non è un tool custom (es. Proton ufficiale).
func (s *Scanner) findCompatToolDir(name string) string {
	for _, base := range s.compatToolDirs() {
		entries, err := os.ReadDir(base)
		if err != nil {
			continue
		}
		for _, e := range entries {
			dir := filepath.Join(base, e.Name())
			data, err := os.ReadFile(filepath.Join(dir, "compatibilitytool.vdf"))
			if err != nil {
				continue
			}
			tools := parseKV(string(data)).GetChild("compatibilitytools")
			if tools != nil {
				tools = tools.GetChild("compat_tools")
			}
			if tools == nil {
				continue
			}
			tool := tools.GetChild(name)
			if tool == nil {
				continue
			}
			path, _ := tool.Get("install_path")
			if path == "" {
				path = "."
			}
			if !filepath.IsAbs(path) {
				path = filepath.Join(dir, path)
			}
			return filepath.Clean(path)
		}
	}
	return ""
}

// CompatToolNeedsNoRuntime dice se il compat tool attivo per appId è un Proton
// custom senza runtime dichiarato, per cui protontricks va lanciato con
// --no-runtime. Nel dubbio (tool non trovato, Proton ufficiale) risponde false.
func (s *Scanner) CompatToolNeedsNoRuntime(appId string) bool {
	name := s.activeCompatToolName(appId)
	if name == "" {
		return false
	}
	dir := s.findCompatToolDir(name)
	if dir == "" {
		return false
	}
	data, err := os.ReadFile(filepath.Join(dir, "toolmanifest.vdf"))
	if err != nil {
		return false
	}
	manifest := parseKV(string(data)).GetChild("manifest")
	if manifest == nil {
		return false
	}
	req, _ := manifest.Get("require_tool_appid")
	return req == ""
}
