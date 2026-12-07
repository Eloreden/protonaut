package backend

import (
	"bytes"
	"debug/pe"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"Protonaut/backend/models"
)

// ---------------------------------------------------------------------------
// Installer di Wand (ex WeMod)
//
// Il setup di Wand è un installer Squirrel: installa in
// AppData\Local\Wand del prefisso e alla fine avvia Wand da solo, senza
// argomenti, quindi con la finestra nera (vedi companionArgs). L'installer:
//  1. lancia il setup scelto dall'utente nel prefisso del gioco;
//  2. chiude il Wand avviato dal setup;
//  3. sposta l'installazione fuori dal prefisso (~/Documenti/Wand, come
//     HunterPie) e i dati utente in <Wand>/UserData;
//  4. aggiunge il companion per il gioco;
//  5. controlla che nel prefisso ci sia .NET Framework, che serve al servizio
//     ausiliario di Wand.
// ---------------------------------------------------------------------------

// Passi dell'installazione, inviati al frontend come chiavi di traduzione.
const (
	WandStepSetup   = "wand.step.setup"
	WandStepWait    = "wand.step.wait"
	WandStepMove    = "wand.step.move"
	WandStepDotnet  = "wand.step.dotnet"
	wandSetupTimout = 10 * time.Minute
)

// GamePrefix restituisce il prefisso Wine (…/compatdata/<appId>/pfx) del gioco.
func (s *Scanner) GamePrefix(appId string) (string, error) {
	games, err := s.GetInstalledGames()
	if err != nil {
		return "", err
	}
	for _, g := range games {
		if g.AppID != appId {
			continue
		}
		steamapps := filepath.Dir(filepath.Dir(g.FullPath))
		pfx := filepath.Join(steamapps, "compatdata", appId, "pfx")
		if fi, err := os.Stat(filepath.Join(pfx, "drive_c")); err == nil && fi.IsDir() {
			return pfx, nil
		}
		return "", errors.New(T("err.noPrefix"))
	}
	return "", errors.New(T("err.gameNotFound"))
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

// WandDefaultDir è dove l'installer mette Wand.
func WandDefaultDir() string {
	return filepath.Join(documentsDir(), "Wand")
}

// InstallWand esegue l'installazione descritta sopra. progress riceve la
// chiave del passo corrente.
func (cm *CompanionManager) InstallWand(appId, setupPath string, progress func(string)) (models.WandInstallResult, error) {
	res := models.WandInstallResult{}
	if progress == nil {
		progress = func(string) {}
	}

	pfx, err := cm.scanner.GamePrefix(appId)
	if err != nil {
		return res, err
	}
	user := filepath.Join(pfx, "drive_c", "users", "steamuser", "AppData")
	localWand := filepath.Join(user, "Local", "Wand")
	roamingWand := filepath.Join(user, "Roaming", "Wand")
	dest := WandDefaultDir()

	// 1. setup nel prefisso del gioco
	progress(WandStepSetup)
	args := []string{"--no-bwrap"}
	if cm.scanner.CompatToolNeedsNoRuntime(appId) {
		args = append(args, "--no-runtime")
	}
	args = append(args, "--appid", appId, setupPath)
	cmd := exec.Command("protontricks-launch", args...)
	cmd.Dir = filepath.Dir(setupPath)
	cmd.Env = companionEnv()
	if err := runWithTimeout(cmd, wandSetupTimout); err != nil {
		return res, fmt.Errorf("%s: %w", T("err.wandSetup"), err)
	}

	// 2. il setup avvia Wand da solo: aspettiamo che compaia e lo chiudiamo
	progress(WandStepWait)
	if resolveCompanionExe(filepath.Join(localWand, "Wand.exe")) == filepath.Join(localWand, "Wand.exe") {
		return res, errors.New(T("err.wandNotInstalled"))
	}
	marker := []string{`\AppData\Local\Wand\`, localWand + "/"}
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		killPrefixProcesses(pfx, marker)
		time.Sleep(time.Second)
	}
	if err := waitPrefixProcessesGone(pfx, marker, 20*time.Second); err != nil {
		return res, err
	}

	// 3. sposta l'installazione e i dati utente fuori dal prefisso. Se la
	// copia portatile è aperta (in qualsiasi prefisso) non la si sovrascrive.
	progress(WandStepMove)
	if len(prefixProcesses("", []string{dest + "/", toWinePath(dest) + `\`})) > 0 {
		return res, errors.New(T("err.wandRunning"))
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return res, err
	}
	if err := copyTree(localWand, dest); err != nil {
		return res, fmt.Errorf("%s: %w", T("err.wandMove"), err)
	}
	// I dati utente si spostano solo la prima volta: se UserData c'è già
	// (login fatto), resta quello e AppData\Roaming\Wand non si tocca.
	userData := filepath.Join(dest, "UserData")
	if _, err := os.Stat(userData); os.IsNotExist(err) {
		if _, err := os.Stat(roamingWand); err == nil {
			if err := copyTree(roamingWand, userData); err != nil {
				return res, fmt.Errorf("%s: %w", T("err.wandMove"), err)
			}
			_ = os.Remove(filepath.Join(userData, "lockfile"))
			_ = os.RemoveAll(roamingWand)
		}
	}
	_ = os.RemoveAll(localWand)

	// 4. companion: Wand portatile al posto di eventuali copie nel prefisso
	res.ExePath = filepath.Join(dest, "Wand.exe")
	for _, c := range cm.GetCompanions()[appId] {
		if strings.HasPrefix(c.ExePath, localWand+"/") {
			_ = cm.RemoveCompanion(appId, c.ExePath)
		}
	}
	if err := cm.AddCompanion(appId, res.ExePath); err != nil {
		return res, err
	}

	// 5. .NET Framework nel prefisso
	progress(WandStepDotnet)
	res.DotnetReady = DotnetFrameworkReady(pfx)
	return res, nil
}

// DotnetFrameworkReady dice se nel prefisso c'è .NET Framework 4.x di
// Microsoft: mscorlib.dll a 64 bit in Framework64 (quella di Wine Mono è a
// 32 bit) e mscoree.dll non builtin di Wine.
func DotnetFrameworkReady(pfx string) bool {
	win := filepath.Join(pfx, "drive_c", "windows")
	f, err := pe.Open(filepath.Join(win, "Microsoft.NET", "Framework64", "v4.0.30319", "mscorlib.dll"))
	if err != nil {
		return false
	}
	machine := f.FileHeader.Machine
	f.Close()
	if machine != pe.IMAGE_FILE_MACHINE_AMD64 {
		return false
	}
	return !isWineBuiltin(filepath.Join(win, "system32", "mscoree.dll"))
}

// isWineBuiltin riconosce le DLL builtin/placeholder di Wine dalla firma
// che Wine scrive dopo l'header DOS.
func isWineBuiltin(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return true // mancante: equivale a non nativa
	}
	defer f.Close()
	head := make([]byte, 0x80)
	n, _ := f.Read(head)
	return bytes.Contains(head[:n], []byte("Wine builtin DLL")) ||
		bytes.Contains(head[:n], []byte("Wine placeholder DLL"))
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

func killPrefixProcesses(pfx string, markers []string) {
	for _, pid := range prefixProcesses(pfx, markers) {
		_ = syscall.Kill(pid, syscall.SIGTERM)
	}
}

// waitPrefixProcessesGone aspetta che i processi spariscano; allo scadere li
// termina con SIGKILL.
func waitPrefixProcessesGone(pfx string, markers []string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if len(prefixProcesses(pfx, markers)) == 0 {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	for _, pid := range prefixProcesses(pfx, markers) {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
	time.Sleep(time.Second)
	if len(prefixProcesses(pfx, markers)) > 0 {
		return errors.New(T("err.wandStillRunning"))
	}
	return nil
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
