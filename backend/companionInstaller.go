package backend

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"Protonaut/backend/models"
)

// ---------------------------------------------------------------------------
// Installer dei companion
//
// I companion (HunterPie, trainer, mod manager...) conviene tenerli fuori dai
// prefissi dei giochi, in ~/Documenti/<nome>, e lanciarli nel prefisso del
// gioco solo quando serve. Molti però si distribuiscono solo come setup per
// Windows. L'installer:
//  1. crea un prefisso Proton temporaneo e si annota le cartelle che ci sono;
//  2. ci esegue il setup scelto dall'utente e aspetta che Proton finisca
//     (se il setup apre il programma alla fine, l'utente lo chiude);
//  3. copia in ~/Documenti le cartelle nuove create dal setup in
//     AppData\Local, Program Files e Program Files (x86);
//  4. cancella il prefisso temporaneo.
// Nessun prefisso di gioco viene toccato; il companion si aggiunge poi ai
// giochi con "+ Companion".
// ---------------------------------------------------------------------------

// Passi dell'installazione, inviati al frontend come chiavi di traduzione.
const (
	InstallStepPrefix = "install.step.prefix"
	InstallStepSetup  = "install.step.setup"
	InstallStepCopy   = "install.step.copy"
	InstallStepUnpack = "install.step.unpack"
	installTimeout    = 30 * time.Minute
)

// installRoots sono le cartelle del prefisso (relative a drive_c) in cui i
// setup mettono i programmi.
var installRoots = []string{
	"users/steamuser/AppData/Local",
	"Program Files",
	"Program Files (x86)",
}

// installIgnored sono cartelle che Wine o i runtime creano da sé.
var installIgnored = map[string]bool{
	"temp": true, "microsoft": true, "dxvk": true, "vkd3d-proton": true,
	"d3dscache": true, "crashdumps": true, "nvidia": true, "nvidia corporation": true,
	"windows nt": true, "common files": true, "internet explorer": true,
	"windows media player": true, "mesa_shader_cache": true,
}

// documentsDir è la cartella Documenti dell'utente (XDG), con ripiego su ~/Documents.
func documentsDir() string {
	if out, err := exec.Command("xdg-user-dir", "DOCUMENTS").Output(); err == nil {
		if d := strings.TrimSpace(string(out)); d != "" && d != homeDir() {
			return d
		}
	}
	return filepath.Join(homeDir(), "Documents")
}

// installerProton sceglie il Proton con cui far girare il setup fuori da
// Steam: il compat tool di default se è un Proton custom, altrimenti il primo
// Proton custom trovato. Si preferiscono quelli senza runtime (girano
// direttamente sull'host).
func (s *Scanner) installerProton() (string, error) {
	var candidates []string
	if name := s.activeCompatToolName("0"); name != "" {
		if dir := s.findCompatToolDir(name); dir != "" {
			candidates = append(candidates, dir)
		}
	}
	for _, base := range s.compatToolDirs() {
		entries, _ := os.ReadDir(base)
		for _, e := range entries {
			candidates = append(candidates, filepath.Join(base, e.Name()))
		}
	}
	fallback := ""
	for _, dir := range candidates {
		if fi, err := os.Stat(filepath.Join(dir, "proton")); err != nil || fi.IsDir() {
			continue
		}
		if !toolRequiresRuntime(dir) {
			return dir, nil
		}
		if fallback == "" {
			fallback = dir
		}
	}
	if fallback != "" {
		return fallback, nil
	}
	return "", errors.New(T("err.noProton"))
}

// toolRequiresRuntime dice se il toolmanifest.vdf del Proton chiede un runtime.
func toolRequiresRuntime(dir string) bool {
	data, err := os.ReadFile(filepath.Join(dir, "toolmanifest.vdf"))
	if err != nil {
		return false
	}
	manifest := parseKV(string(data)).GetChild("manifest")
	if manifest == nil {
		return false
	}
	req, _ := manifest.Get("require_tool_appid")
	return req != ""
}

// steamClientRoot è la root del client Steam, che Proton vuole conoscere.
func (s *Scanner) steamClientRoot() string {
	for _, root := range s.steamRoots() {
		if fi, err := os.Stat(filepath.Join(root, "steamapps")); err == nil && fi.IsDir() {
			return root
		}
	}
	return s.steamRoots()[0]
}

// InstallCompanion installa il setup scelto in ~/Documenti e restituisce le
// cartelle create e gli eseguibili trovati. progress riceve la chiave del
// passo corrente.
func (s *Scanner) InstallCompanion(setupPath string, progress func(string)) (models.CompanionInstallResult, error) {
	return s.installCompanionTo(setupPath, documentsDir(), progress)
}

func (s *Scanner) installCompanionTo(setupPath, destRoot string, progress func(string)) (models.CompanionInstallResult, error) {
	res := models.CompanionInstallResult{}
	if progress == nil {
		progress = func(string) {}
	}
	if strings.EqualFold(filepath.Ext(setupPath), ".nupkg") {
		progress(InstallStepUnpack)
		return installNupkg(setupPath, destRoot)
	}
	proton, err := s.installerProton()
	if err != nil {
		return res, err
	}
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		cacheDir = filepath.Join(homeDir(), ".cache")
	}
	if err := os.MkdirAll(filepath.Join(cacheDir, "Protonaut"), 0o755); err != nil {
		return res, err
	}
	compat, err := os.MkdirTemp(filepath.Join(cacheDir, "Protonaut"), "companion-setup-")
	if err != nil {
		return res, err
	}
	defer os.RemoveAll(compat)
	pfx := filepath.Join(compat, "pfx")
	env := append(companionEnv(),
		"STEAM_COMPAT_DATA_PATH="+compat,
		"STEAM_COMPAT_CLIENT_INSTALL_PATH="+s.steamClientRoot(),
		"SteamAppId=0", "SteamGameId=0",
		"WINEDEBUG=-all",
	)
	defer killWinePrefix(proton, pfx, env)

	// 1. prefisso temporaneo e fotografia delle cartelle esistenti
	progress(InstallStepPrefix)
	boot := exec.Command(filepath.Join(proton, "proton"), "run", "wineboot", "-u")
	boot.Env = env
	if err := runWithTimeout(boot, 5*time.Minute); err != nil {
		return res, fmt.Errorf("%s: %w", T("err.installPrefix"), err)
	}
	before := listInstallDirs(pfx)

	// 2. setup: Proton termina quando tutti i programmi del prefisso sono chiusi
	progress(InstallStepSetup)
	cmd := exec.Command(filepath.Join(proton, "proton"), "run", setupPath)
	cmd.Dir = filepath.Dir(setupPath)
	cmd.Env = env
	if err := runWithTimeout(cmd, installTimeout); err != nil {
		return res, fmt.Errorf("%s: %w", T("err.installSetup"), err)
	}
	killWinePrefix(proton, pfx, env)

	// 3. copia delle cartelle nuove in ~/Documenti
	progress(InstallStepCopy)
	var created []string
	for dir := range listInstallDirs(pfx) {
		if !before[dir] && containsExe(dir, 3) {
			created = append(created, dir)
		}
	}
	if len(created) == 0 {
		return res, errors.New(T("err.installNothing"))
	}
	sort.Strings(created)
	for _, src := range created {
		dest := filepath.Join(destRoot, filepath.Base(src))
		if len(prefixProcesses("", []string{dest + "/", toWinePath(dest) + `\`})) > 0 {
			return res, fmt.Errorf("%s: %s", T("err.installRunning"), dest)
		}
		if err := os.MkdirAll(dest, 0o755); err != nil {
			return res, err
		}
		if err := copyTree(src, dest); err != nil {
			return res, fmt.Errorf("%s: %w", T("err.installCopy"), err)
		}
		res.Dirs = append(res.Dirs, dest)
		res.Exes = append(res.Exes, topLevelExes(dest)...)
	}
	return res, nil
}

// installNupkg installa un pacchetto Squirrel (.nupkg, uno zip) senza
// eseguire niente: il contenuto di lib/<framework>/ va in
// <destRoot>/<id>/app-<versione>/, come farebbe Squirrel, ma senza Update.exe,
// così l'app non si aggiorna da sola. Serve per versioni vecchie distribuite
// solo come pacchetto (es. WeMod 11.6.0).
func installNupkg(path, destRoot string) (models.CompanionInstallResult, error) {
	res := models.CompanionInstallResult{}
	zr, err := zip.OpenReader(path)
	if err != nil {
		return res, fmt.Errorf("%s: %w", T("err.nupkgInvalid"), err)
	}
	defer zr.Close()

	id, version := "", ""
	for _, f := range zr.File {
		if strings.HasSuffix(strings.ToLower(f.Name), ".nuspec") && !strings.Contains(f.Name, "/") {
			id, version = readNuspec(f)
			break
		}
	}
	if id == "" || version == "" || strings.ContainsAny(id+version, `/\`) || strings.Contains(id+version, "..") {
		return res, errors.New(T("err.nupkgInvalid"))
	}

	// lib/<framework>/...: si prende il primo framework trovato
	prefix := ""
	for _, f := range zr.File {
		parts := strings.SplitN(f.Name, "/", 3)
		if len(parts) == 3 && parts[0] == "lib" && parts[2] != "" {
			prefix = parts[0] + "/" + parts[1] + "/"
			break
		}
	}
	if prefix == "" {
		return res, errors.New(T("err.nupkgInvalid"))
	}

	root := filepath.Join(destRoot, id)
	appDir := filepath.Join(root, "app-"+version)
	if len(prefixProcesses("", []string{appDir + "/", toWinePath(appDir) + `\`})) > 0 {
		return res, fmt.Errorf("%s: %s", T("err.installRunning"), appDir)
	}
	for _, f := range zr.File {
		if !strings.HasPrefix(f.Name, prefix) || strings.HasSuffix(f.Name, "/") {
			continue
		}
		rel := filepath.FromSlash(strings.TrimPrefix(f.Name, prefix))
		target := filepath.Join(appDir, rel)
		// niente percorsi che escono dalla cartella (zip slip)
		if !strings.HasPrefix(target, appDir+string(filepath.Separator)) {
			return res, errors.New(T("err.nupkgInvalid"))
		}
		if err := extractZipFile(f, target); err != nil {
			return res, fmt.Errorf("%s: %w", T("err.installCopy"), err)
		}
	}
	res.Dirs = []string{appDir}
	res.Exes = topLevelExes(appDir)
	return res, nil
}

// readNuspec legge id e versione dal manifest del pacchetto.
func readNuspec(f *zip.File) (id, version string) {
	rc, err := f.Open()
	if err != nil {
		return "", ""
	}
	defer rc.Close()
	var spec struct {
		Metadata struct {
			ID      string `xml:"id"`
			Version string `xml:"version"`
		} `xml:"metadata"`
	}
	if err := xml.NewDecoder(io.LimitReader(rc, 1<<20)).Decode(&spec); err != nil {
		return "", ""
	}
	return strings.TrimSpace(spec.Metadata.ID), strings.TrimSpace(spec.Metadata.Version)
}

func extractZipFile(f *zip.File, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	mode := os.FileMode(0o644)
	if strings.EqualFold(filepath.Ext(target), ".exe") || strings.EqualFold(filepath.Ext(target), ".dll") {
		mode = 0o755
	}
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, rc); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// listInstallDirs restituisce le cartelle di primo livello sotto installRoots
// (percorsi assoluti), escluse quelle di Wine/runtime.
func listInstallDirs(pfx string) map[string]bool {
	dirs := map[string]bool{}
	for _, root := range installRoots {
		base := filepath.Join(pfx, "drive_c", root)
		entries, _ := os.ReadDir(base)
		for _, e := range entries {
			if e.IsDir() && !installIgnored[strings.ToLower(e.Name())] {
				dirs[filepath.Join(base, e.Name())] = true
			}
		}
	}
	return dirs
}

// containsExe dice se sotto dir (fino a depth livelli) c'è un .exe.
func containsExe(dir string, depth int) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".exe") {
			return true
		}
		if e.IsDir() && depth > 1 && containsExe(filepath.Join(dir, e.Name()), depth-1) {
			return true
		}
	}
	return false
}

// topLevelExes elenca gli .exe nella cartella, esclusi updater e disinstallatori.
func topLevelExes(dir string) []string {
	entries, _ := os.ReadDir(dir)
	var exes []string
	for _, e := range entries {
		name := strings.ToLower(e.Name())
		if e.IsDir() || filepath.Ext(name) != ".exe" ||
			name == "update.exe" || name == "squirrel.exe" || strings.HasSuffix(name, "_executionstub.exe") || strings.HasPrefix(name, "unins") || strings.Contains(name, "uninstall") {
			continue
		}
		exes = append(exes, filepath.Join(dir, e.Name()))
	}
	return exes
}

// killWinePrefix chiude tutti i processi del prefisso con il wineserver del
// Proton usato.
func killWinePrefix(proton, pfx string, env []string) {
	for _, sub := range []string{"files", "dist"} {
		ws := filepath.Join(proton, sub, "bin", "wineserver")
		if _, err := os.Stat(ws); err != nil {
			continue
		}
		cmd := exec.Command(ws, "-k")
		cmd.Env = append(env, "WINEPREFIX="+pfx)
		_ = runWithTimeout(cmd, 20*time.Second)
		return
	}
	for _, pid := range prefixProcesses(pfx, []string{""}) {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
}

// runWithTimeout esegue cmd e lo termina se supera il timeout.
func runWithTimeout(cmd *exec.Cmd, timeout time.Duration) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(timeout):
		_ = cmd.Process.Kill()
		<-done
		return errors.New("timeout")
	}
}

// prefixProcesses restituisce i PID dei processi del prefisso pfx la cui riga
// di comando contiene uno dei marker. Con pfx vuoto, di qualsiasi prefisso.
func prefixProcesses(pfx string, markers []string) []int {
	entries, _ := os.ReadDir("/proc")
	var pids []int
	self := os.Getpid()
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid == self {
			continue
		}
		cmdline, err := os.ReadFile(filepath.Join("/proc", e.Name(), "cmdline"))
		if err != nil {
			continue
		}
		line := string(bytes.ReplaceAll(cmdline, []byte{0}, []byte{' '}))
		match := false
		for _, m := range markers {
			if strings.Contains(strings.ToLower(line), strings.ToLower(m)) {
				match = true
				break
			}
		}
		if !match {
			continue
		}
		if pfx != "" {
			environ, err := os.ReadFile(filepath.Join("/proc", e.Name(), "environ"))
			if err != nil || filepath.Clean(envValue(environ, "WINEPREFIX")) != filepath.Clean(pfx) {
				continue
			}
		}
		pids = append(pids, pid)
	}
	return pids
}

// copyTree copia ricorsivamente src dentro dst (sovrascrivendo i file),
// preservando i permessi. I symlink vengono ricreati come tali.
func copyTree(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			_ = os.Remove(target)
			return os.Symlink(link, target)
		case info.IsDir():
			return os.MkdirAll(target, info.Mode().Perm()|0o700)
		default:
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			return os.WriteFile(target, data, info.Mode().Perm())
		}
	})
}
