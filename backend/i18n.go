package backend

import (
	"os"
	"strings"
	"sync/atomic"
)

var supportedLanguages = map[string]bool{"en": true, "it": true}

var currentLanguage atomic.Value

var translations = map[string]map[string]string{
	"en": {
		"dialog.selectCompanion":    "Select companion exe",
		"dialog.windowsExe":         "Windows executables (*.exe)",
		"dialog.allFiles":           "All files (*)",
		"dialog.selectWandSetup":    "Select the Wand setup (WandSetup.exe)",
		"err.gameNotFound":          "game not found in the Steam libraries",
		"err.noPrefix":              "the game has no Proton prefix yet: start it once from Steam",
		"err.wandSetup":             "the Wand setup failed",
		"err.wandNotInstalled":      "the setup finished but Wand is not in the prefix",
		"err.wandStillRunning":      "could not close the Wand started by the setup",
		"err.wandRunning":           "Wand is open: close it and try again",
		"err.wandMove":              "could not move Wand out of the prefix",
		"err.vdfNotFound":           "libraryfolders.vdf not found in any known Steam root",
		"err.updateAppImageOnly":    "in-app update is only available for the AppImage version",
		"err.appImageUpdateMissing": "AppImageUpdate not found: install 'appimageupdate' or AppImageLauncher",
	},
	"it": {
		"dialog.selectCompanion":    "Seleziona companion exe",
		"dialog.windowsExe":         "Eseguibili Windows (*.exe)",
		"dialog.allFiles":           "Tutti i file (*)",
		"dialog.selectWandSetup":    "Seleziona il setup di Wand (WandSetup.exe)",
		"err.gameNotFound":          "gioco non trovato nelle librerie Steam",
		"err.noPrefix":              "il gioco non ha ancora un prefisso Proton: avvialo una volta da Steam",
		"err.wandSetup":             "il setup di Wand non è riuscito",
		"err.wandNotInstalled":      "il setup è finito ma Wand non è nel prefisso",
		"err.wandStillRunning":      "impossibile chiudere il Wand avviato dal setup",
		"err.wandRunning":           "Wand è aperto: chiudilo e riprova",
		"err.wandMove":              "impossibile spostare Wand fuori dal prefisso",
		"err.vdfNotFound":           "libraryfolders.vdf non trovato in nessuna root Steam nota",
		"err.updateAppImageOnly":    "l'aggiornamento in-app è disponibile solo per la versione AppImage",
		"err.appImageUpdateMissing": "AppImageUpdate non trovato: installa 'appimageupdate' o AppImageLauncher",
	},
}

// ResolveLanguage converte la preferenza utente ("" = automatica) in un
// codice lingua supportato, ricavando quella di sistema dalle variabili locale.
func ResolveLanguage(pref string) string {
	if supportedLanguages[pref] {
		return pref
	}
	for _, env := range []string{"LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"} {
		v := os.Getenv(env)
		if v == "" {
			continue
		}
		code := strings.ToLower(v)
		if i := strings.IndexAny(code, "_.@:-"); i >= 0 {
			code = code[:i]
		}
		if supportedLanguages[code] {
			return code
		}
	}
	return "en"
}

// SetLanguage imposta la lingua usata dalle stringhe del backend.
func SetLanguage(pref string) {
	currentLanguage.Store(ResolveLanguage(pref))
}

// T restituisce la stringa tradotta per la chiave nella lingua corrente.
func T(key string) string {
	lang, _ := currentLanguage.Load().(string)
	if lang == "" {
		lang = ResolveLanguage("")
	}
	if s, ok := translations[lang][key]; ok {
		return s
	}
	if s, ok := translations["en"][key]; ok {
		return s
	}
	return key
}
