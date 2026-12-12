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
		"dialog.selectSetup":        "Select the companion setup (.exe) or package (.nupkg)",
		"err.noProton":              "no Proton found to run the setup",
		"err.installPrefix":         "could not create the temporary prefix",
		"err.installSetup":          "the setup did not finish",
		"err.installNothing":        "the setup did not install any program in AppData\\Local or Program Files",
		"err.installRunning":        "the program is open: close it and try again",
		"err.installCopy":           "could not copy the program to Documents",
		"err.nupkgInvalid":          "not a valid Squirrel package (.nupkg)",
		"err.gameNotFound":          "game not found in the Steam libraries",
		"err.noPrefix":              "the game has no Proton prefix yet: start it once from Steam",
		"err.noGameProton":          "the game's Proton was not found",
		"err.gameRunning":           "the game (or a program in its prefix) is running: close it and try again",
		"err.noCabextract":          "cabextract is missing: install it (e.g. sudo pacman -S cabextract)",
		"err.dotnetDownload":        "could not download .NET from Microsoft",
		"err.dotnetPrepare":         "could not prepare the prefix for .NET",
		"err.dotnetInstall":         "the .NET Framework 4.8 installer failed",
		"err.dotnetMscoree":         "could not install mscoree.dll",
		"err.dotnetRegistry":        "could not update the prefix registry",
		"err.dotnetNotReady":        "installation finished but .NET Framework is not detected in the prefix",
		"dialog.setupOrPackage":     "Setup or Squirrel package (*.exe, *.nupkg)",
		"err.vdfNotFound":           "libraryfolders.vdf not found in any known Steam root",
		"err.updateAppImageOnly":    "in-app update is only available for the AppImage version",
		"err.appImageUpdateMissing": "AppImageUpdate not found: install 'appimageupdate' or AppImageLauncher",
		"err.noGameDir":             "the game folder does not exist",
		"err.openFolder":            "could not open the folder: xdg-open is missing",
	},
	"it": {
		"dialog.selectCompanion":    "Seleziona companion exe",
		"dialog.windowsExe":         "Eseguibili Windows (*.exe)",
		"dialog.allFiles":           "Tutti i file (*)",
		"dialog.selectSetup":        "Seleziona il setup (.exe) o il pacchetto (.nupkg) del companion",
		"err.noProton":              "nessun Proton trovato per eseguire il setup",
		"err.installPrefix":         "impossibile creare il prefisso temporaneo",
		"err.installSetup":          "il setup non si è concluso",
		"err.installNothing":        "il setup non ha installato nessun programma in AppData\\Local o Program Files",
		"err.installRunning":        "il programma è aperto: chiudilo e riprova",
		"err.installCopy":           "impossibile copiare il programma in Documenti",
		"err.nupkgInvalid":          "non è un pacchetto Squirrel (.nupkg) valido",
		"err.gameNotFound":          "gioco non trovato nelle librerie Steam",
		"err.noPrefix":              "il gioco non ha ancora un prefisso Proton: avvialo una volta da Steam",
		"err.noGameProton":          "Proton del gioco non trovato",
		"err.gameRunning":           "il gioco (o un programma nel suo prefisso) è aperto: chiudilo e riprova",
		"err.noCabextract":          "manca cabextract: installalo (es. sudo pacman -S cabextract)",
		"err.dotnetDownload":        "impossibile scaricare .NET da Microsoft",
		"err.dotnetPrepare":         "impossibile preparare il prefisso per .NET",
		"err.dotnetInstall":         "l'installer di .NET Framework 4.8 non è riuscito",
		"err.dotnetMscoree":         "impossibile installare mscoree.dll",
		"err.dotnetRegistry":        "impossibile aggiornare il registro del prefisso",
		"err.dotnetNotReady":        "installazione finita ma .NET Framework non risulta nel prefisso",
		"dialog.setupOrPackage":     "Setup o pacchetto Squirrel (*.exe, *.nupkg)",
		"err.vdfNotFound":           "libraryfolders.vdf non trovato in nessuna root Steam nota",
		"err.updateAppImageOnly":    "l'aggiornamento in-app è disponibile solo per la versione AppImage",
		"err.appImageUpdateMissing": "AppImageUpdate non trovato: installa 'appimageupdate' o AppImageLauncher",
		"err.noGameDir":             "la cartella del gioco non esiste",
		"err.openFolder":            "impossibile aprire la cartella: manca xdg-open",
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
