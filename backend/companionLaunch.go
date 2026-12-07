package backend

import (
	"os"
	"path/filepath"
	"strings"
)

// ---------------------------------------------------------------------------
// Risoluzione dell'eseguibile e argomenti dei companion
// ---------------------------------------------------------------------------

// companionArgs restituisce gli argomenti aggiunti in automatico a companion
// noti. exePath è l'eseguibile vero (già risolto da resolveCompanionExe).
//
// Wand (ex WeMod):
//   - --disable-remote-fonts: due web font della sua UI hanno il nome di
//     sottofamiglia vuoto e mandano in crash il DirectWrite di Wine 11.0
//     (renderer morto, finestra nera). Corretto in Wine 11.5 (commit 8adc2570,
//     bug 59542), non ancora nei Proton 11. Chromium usa i font di sistema.
//   - --user-data-dir: se Wand è installato fuori da un prefisso (es.
//     ~/Documenti/Wand) lo si usa con più giochi, cioè più prefissi. Senza,
//     login e impostazioni finirebbero in AppData\Roaming\Wand di ogni prefisso;
//     così stanno una volta sola in <cartella di Wand>/UserData.
func companionArgs(exePath string) []string {
	switch strings.ToLower(filepath.Base(exePath)) {
	case "wand.exe", "wemod.exe":
		args := []string{"--disable-remote-fonts"}
		if root := squirrelRoot(exePath); !isInsidePrefix(root) {
			args = append(args, "--user-data-dir="+toWinePath(filepath.Join(root, "UserData")))
		}
		return args
	}
	return nil
}

// squirrelRoot è la cartella dell'app: quella sopra app-<versione> se l'exe
// sta lì dentro, altrimenti la cartella dell'exe.
func squirrelRoot(exePath string) string {
	dir := filepath.Dir(exePath)
	if strings.HasPrefix(strings.ToLower(filepath.Base(dir)), "app-") {
		return filepath.Dir(dir)
	}
	return dir
}

// isInsidePrefix dice se il percorso è dentro il drive_c di un prefisso Wine.
func isInsidePrefix(path string) bool {
	return strings.Contains(filepath.ToSlash(path)+"/", "/drive_c/")
}

// toWinePath converte un percorso assoluto dell'host nel percorso Wine
// sull'unità Z: (che nei prefissi Proton punta a /).
func toWinePath(path string) string {
	return "Z:" + strings.ReplaceAll(filepath.Clean(path), "/", `\`)
}

// resolveCompanionExe sostituisce il lanciatore di un'app Squirrel con
// l'eseguibile vero nella cartella app-<versione> più recente.
//
// Le app Squirrel (Wand, Discord, ...) si installano come
// <dir>\Update.exe + <dir>\<Nome>.exe (lanciatore) + <dir>\app-<x.y.z>\<Nome>.exe.
// Il lanciatore avvia l'app vera e si chiude subito: lanciandolo,
// protontricks-launch terminerebbe all'istante e il watcher rilancerebbe il
// companion a ogni giro finché il gioco è aperto. Se non è un'app Squirrel,
// restituisce exePath invariato.
func resolveCompanionExe(exePath string) string {
	dir := filepath.Dir(exePath)
	if _, err := os.Stat(filepath.Join(dir, "Update.exe")); err != nil {
		return exePath
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return exePath
	}
	name := filepath.Base(exePath)
	best, bestVer := "", ""
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(strings.ToLower(e.Name()), "app-") {
			continue
		}
		ver := e.Name()[len("app-"):]
		if !isSemver(ver) {
			continue
		}
		candidate := findFileFold(filepath.Join(dir, e.Name()), name)
		if candidate == "" {
			continue
		}
		if best == "" || compareVersions(ver, bestVer) > 0 {
			best, bestVer = candidate, ver
		}
	}
	if best == "" {
		return exePath
	}
	return best
}

// findFileFold cerca nella cartella un file con il nome dato, ignorando
// maiuscole/minuscole come fa Windows. "" se non c'è.
func findFileFold(dir, name string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(e.Name(), name) {
			return filepath.Join(dir, e.Name())
		}
	}
	return ""
}
