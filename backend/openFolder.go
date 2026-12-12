package backend

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// GameDir restituisce la cartella di installazione del gioco (steamapps/common/<dir>).
func (s *Scanner) GameDir(appId string) (string, error) {
	games, err := s.GetInstalledGames()
	if err != nil {
		return "", err
	}
	for _, g := range games {
		if g.AppID == appId {
			if fi, err := os.Stat(g.FullPath); err != nil || !fi.IsDir() {
				return "", errors.New(T("err.noGameDir"))
			}
			return g.FullPath, nil
		}
	}
	return "", errors.New(T("err.gameNotFound"))
}

// OpenFolder apre la cartella nel file manager di sistema con xdg-open.
func OpenFolder(dir string) error {
	cmd := exec.Command("xdg-open", dir)
	cmd.Dir = homeDir()
	cmd.Env = hostEnv()
	if err := cmd.Start(); err != nil {
		return errors.New(T("err.openFolder"))
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// hostEnv è l'ambiente dell'app senza quello che vi aggiunge l'AppImage.
// L'AppRun del plugin GTK di linuxdeploy fa puntare GTK_PATH, GIO_MODULE_DIR,
// XDG_DATA_DIRS, ecc. dentro $APPDIR: il file manager lanciato da xdg-open li
// erediterebbe e caricherebbe le librerie bundlate invece di quelle di sistema.
// Fuori dall'AppImage l'ambiente resta com'è.
func hostEnv() []string {
	appdir := os.Getenv("APPDIR")
	if appdir == "" {
		return os.Environ()
	}
	env := []string{}
	for _, kv := range os.Environ() {
		key, val, _ := strings.Cut(kv, "=")
		if key == "APPDIR" || key == "APPIMAGE" || key == "ARGV0" || key == "OWD" {
			continue
		}
		if !strings.Contains(val, appdir) {
			env = append(env, kv)
			continue
		}
		// Liste di path (PATH, XDG_DATA_DIRS, ...): tieni solo le voci di sistema.
		kept := []string{}
		for _, p := range strings.Split(val, ":") {
			if p != "" && !strings.HasPrefix(filepath.Clean(p), appdir) {
				kept = append(kept, p)
			}
		}
		if len(kept) > 0 {
			env = append(env, key+"="+strings.Join(kept, ":"))
		}
	}
	return env
}
