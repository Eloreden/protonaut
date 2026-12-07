package backend

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// .NET Framework 4.8 nel prefisso di un gioco
//
// Alcuni companion (WeMod/Wand e il loro servizio ausiliario) sono programmi
// .NET Framework e girano nel prefisso del gioco, dove Proton mette solo Wine
// Mono. "winetricks dotnet48" nei prefissi Proton fallisce:
//   - Proton crea fusion.dll, diasymreader.dll, ngen.exe… in
//     Microsoft.NET\Framework*\v4.0.30319 come symlink verso la sua cartella
//     di sola lettura, e l'installer di .NET non li può sovrascrivere
//     (FDICopy failed / 1603);
//   - l'installer di .NET 4.0, che winetricks esegue prima, si ferma (67).
// Procedura che funziona:
//  1. sostituire quei symlink con copie;
//  2. installare direttamente ndp48 (con fusion builtin, come winetricks);
//  3. ndp48 non installa mscoree.dll (su Windows 10 è del sistema): la si
//     prende da netfx_Core.mzz del pacchetto di .NET 4.0;
//  4. registro: mscoree=native, InstallRoot (64/32 bit), Windows 10.
// Si usa il Wine del Proton del gioco: mescolare Wine diversi rompe il prefisso.
// ---------------------------------------------------------------------------

// Passi, inviati al frontend come chiavi di traduzione.
const (
	DotnetStepDownload = "dotnet.step.download"
	DotnetStepPrepare  = "dotnet.step.prepare"
	DotnetStepInstall  = "dotnet.step.install"
	DotnetStepMscoree  = "dotnet.step.mscoree"
	DotnetStepRegistry = "dotnet.step.registry"
)

// dotnetMinRelease è il valore "Release" di .NET Framework 4.7.1, la versione
// richiesta dal servizio di WeMod/Wand.
const dotnetMinRelease = 461308

type msDownload struct {
	winetricksDir string // cartella della cache di winetricks da riusare
	file          string
	url           string
	sha256        string
}

// Stessi file e hash di winetricks.
var (
	ndp48 = msDownload{"dotnet48", "ndp48-x86-x64-allos-enu.exe",
		"https://download.visualstudio.microsoft.com/download/pr/7afca223-55d2-470a-8edc-6a1739ae3252/abd170b4b0ec15ad0222a809b761a036/ndp48-x86-x64-allos-enu.exe",
		"95889d6de3f2070c07790ad6cf2000d33d9a1bdfc6a381725ab82ab1c314fd53"}
	dotnet40 = msDownload{"dotnet40", "dotNetFx40_Full_x86_x64.exe",
		"https://download.microsoft.com/download/9/5/A/95A9616B-7A37-4AF6-BC36-D6EA96C8DAAE/dotNetFx40_Full_x86_x64.exe",
		"65e064258f2e418816b304f646ff9e87af101e4c9552ab064bb74d281c38659f"}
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

// DotnetReady dice se nel prefisso del gioco c'è .NET Framework ≥ 4.7.1 di
// Microsoft con la sua mscoree.dll.
func (s *Scanner) DotnetReady(appId string) (bool, error) {
	pfx, err := s.GamePrefix(appId)
	if err != nil {
		return false, err
	}
	return dotnetReadyIn(pfx), nil
}

func dotnetReadyIn(pfx string) bool {
	rel := regDword(filepath.Join(pfx, "system.reg"),
		`[Software\\Microsoft\\NET Framework Setup\\NDP\\v4\\Full]`, "Release")
	if rel < dotnetMinRelease {
		return false
	}
	return !isWineBuiltin(filepath.Join(pfx, "drive_c", "windows", "system32", "mscoree.dll"))
}

// regDword legge un valore dword da un file .reg di Wine; -1 se manca.
func regDword(regFile, section, name string) int64 {
	f, err := os.Open(regFile)
	if err != nil {
		return -1
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	in := false
	key := `"` + name + `"=dword:`
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "[") {
			in = strings.HasPrefix(strings.ToLower(line), strings.ToLower(section))
			continue
		}
		if in && strings.HasPrefix(line, key) {
			v, err := strconv.ParseInt(strings.TrimPrefix(line, key), 16, 64)
			if err != nil {
				return -1
			}
			return v
		}
	}
	return -1
}

// isWineBuiltin riconosce le DLL builtin/placeholder di Wine dalla firma che
// Wine scrive dopo l'header DOS. Un file mancante conta come non nativo.
func isWineBuiltin(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return true
	}
	defer f.Close()
	head := make([]byte, 0x80)
	n, _ := f.Read(head)
	return bytes.Contains(head[:n], []byte("Wine builtin DLL")) ||
		bytes.Contains(head[:n], []byte("Wine placeholder DLL"))
}

// gameWine restituisce wine e wineserver del Proton usato dal gioco.
func (s *Scanner) gameWine(appId string) (wine, wineserver string, err error) {
	name := s.activeCompatToolName(appId)
	var dirs []string
	if name != "" {
		if d := s.findCompatToolDir(name); d != "" {
			dirs = append(dirs, d)
		}
	}
	// Proton ufficiali: in steamapps/common/<Proton …>
	if len(dirs) == 0 {
		for _, root := range s.steamRoots() {
			matches, _ := filepath.Glob(filepath.Join(root, "steamapps", "common", "Proton*"))
			for i := len(matches) - 1; i >= 0; i-- {
				dirs = append(dirs, matches[i])
			}
		}
	}
	for _, d := range dirs {
		for _, sub := range []string{"files", "dist"} {
			w := filepath.Join(d, sub, "bin", "wine")
			ws := filepath.Join(d, sub, "bin", "wineserver")
			if fileExists(w) && fileExists(ws) {
				return w, ws, nil
			}
		}
	}
	return "", "", errors.New(T("err.noGameProton"))
}

func fileExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir()
}

// InstallDotnet installa .NET Framework 4.8 nel prefisso del gioco.
func (s *Scanner) InstallDotnet(appId string, progress func(string)) error {
	if progress == nil {
		progress = func(string) {}
	}
	if _, err := exec.LookPath("cabextract"); err != nil {
		return errors.New(T("err.noCabextract"))
	}
	pfx, err := s.GamePrefix(appId)
	if err != nil {
		return err
	}
	if len(prefixProcesses(pfx, []string{""})) > 0 {
		return errors.New(T("err.gameRunning"))
	}
	wine, wineserver, err := s.gameWine(appId)
	if err != nil {
		return err
	}
	return installDotnetIn(pfx, wine, wineserver, progress)
}

func installDotnetIn(pfx, wine, wineserver string, progress func(string)) error {
	progress(DotnetStepDownload)
	ndpExe, err := ensureDownload(ndp48)
	if err != nil {
		return err
	}
	nf40Exe, err := ensureDownload(dotnet40)
	if err != nil {
		return err
	}

	env := append(companionEnv(), "WINEPREFIX="+pfx, "WINEDEBUG=-all")
	run := func(dir string, extraEnv []string, args ...string) error {
		cmd := exec.Command(wine, args...)
		cmd.Dir = dir
		cmd.Env = append(append([]string{}, env...), extraEnv...)
		if err := runWithTimeout(cmd, 20*time.Minute); err != nil {
			return err
		}
		ws := exec.Command(wineserver, "-w")
		ws.Env = env
		return runWithTimeout(ws, 5*time.Minute)
	}
	win := filepath.Join(pfx, "drive_c", "windows")

	// 1. symlink di Proton in Microsoft.NET → copie
	progress(DotnetStepPrepare)
	for _, d := range []string{"Framework", "Framework64"} {
		if err := replaceSymlinks(filepath.Join(win, "Microsoft.NET", d, "v4.0.30319")); err != nil {
			return fmt.Errorf("%s: %w", T("err.dotnetPrepare"), err)
		}
	}
	if err := run(pfx, nil, "winecfg", "-v", "win7"); err != nil {
		return fmt.Errorf("%s: %w", T("err.dotnetPrepare"), err)
	}

	// 2. ndp48
	progress(DotnetStepInstall)
	if err := run(filepath.Dir(ndpExe), []string{"WINEDLLOVERRIDES=fusion=b"},
		filepath.Base(ndpExe), "/sfxlang:1027", "/q", "/norestart"); err != nil {
		return fmt.Errorf("%s: %w", T("err.dotnetInstall"), err)
	}

	// 3. mscoree.dll di Microsoft dal pacchetto di .NET 4.0
	progress(DotnetStepMscoree)
	tmp, err := os.MkdirTemp(cacheSubdir("dotnet"), "nf40-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := run(filepath.Dir(nf40Exe), nil, filepath.Base(nf40Exe), "/x:"+toWinePath(tmp), "/q"); err != nil {
		return fmt.Errorf("%s: %w", T("err.dotnetMscoree"), err)
	}
	cab := exec.Command("cabextract", "-q", "-F", "_003_mscoree_dll_*", "netfx_Core.mzz")
	cab.Dir = tmp
	if out, err := cab.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", T("err.dotnetMscoree"), err, strings.TrimSpace(string(out)))
	}
	for src, dst := range map[string]string{
		"_003_mscoree_dll_amd64": filepath.Join(win, "system32", "mscoree.dll"),
		"_003_mscoree_dll_x86":   filepath.Join(win, "syswow64", "mscoree.dll"),
	} {
		if err := replaceFile(filepath.Join(tmp, src), dst); err != nil {
			return fmt.Errorf("%s: %w", T("err.dotnetMscoree"), err)
		}
	}

	// 4. registro e versione di Windows
	progress(DotnetStepRegistry)
	for _, args := range [][]string{
		{"reg", "add", `HKCU\Software\Wine\DllOverrides`, "/v", "mscoree", "/d", "native", "/f"},
		{"reg", "add", `HKLM\Software\Microsoft\.NETFramework`, "/v", "InstallRoot", "/t", "REG_SZ", "/d", `C:\windows\Microsoft.NET\Framework64\`, "/reg:64", "/f"},
		{"reg", "add", `HKLM\Software\Microsoft\.NETFramework`, "/v", "InstallRoot", "/t", "REG_SZ", "/d", `C:\windows\Microsoft.NET\Framework\`, "/reg:32", "/f"},
		{"winecfg", "-v", "win10"},
	} {
		if err := run(pfx, nil, args...); err != nil {
			return fmt.Errorf("%s: %w", T("err.dotnetRegistry"), err)
		}
	}

	if !dotnetReadyIn(pfx) {
		return errors.New(T("err.dotnetNotReady"))
	}
	return nil
}

// replaceSymlinks sostituisce i symlink nella cartella con copie dei file a
// cui puntano.
func replaceSymlinks(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, e := range entries {
		if e.Type()&os.ModeSymlink == 0 {
			continue
		}
		p := filepath.Join(dir, e.Name())
		target, err := filepath.EvalSymlinks(p)
		if err != nil {
			continue // symlink rotto: lo lascia all'installer
		}
		if err := replaceFile(target, p); err != nil {
			return err
		}
	}
	return nil
}

// replaceFile copia src su dst, togliendo prima dst (anche se è un symlink).
func replaceFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	_ = os.Remove(dst)
	return os.WriteFile(dst, data, 0o755)
}

func cacheSubdir(name string) string {
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		cacheDir = filepath.Join(homeDir(), ".cache")
	}
	d := filepath.Join(cacheDir, "Protonaut", name)
	_ = os.MkdirAll(d, 0o755)
	return d
}

// ensureDownload restituisce il percorso del file: dalla cache di winetricks
// se c'è e l'hash torna, altrimenti scaricato da Microsoft in
// ~/.cache/Protonaut/dotnet e verificato.
func ensureDownload(d msDownload) (string, error) {
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		cacheDir = filepath.Join(homeDir(), ".cache")
	}
	for _, p := range []string{
		filepath.Join(cacheDir, "winetricks", d.winetricksDir, d.file),
		filepath.Join(cacheDir, "Protonaut", "dotnet", d.file),
	} {
		if sum, err := fileSHA256(p); err == nil && sum == d.sha256 {
			return p, nil
		}
	}
	dest := filepath.Join(cacheSubdir("dotnet"), d.file)
	client := &http.Client{Timeout: 30 * time.Minute}
	resp, err := client.Get(d.url)
	if err != nil {
		return "", fmt.Errorf("%s: %w", T("err.dotnetDownload"), err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: HTTP %d", T("err.dotnetDownload"), resp.StatusCode)
	}
	tmp := dest + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(out, h), resp.Body); err != nil {
		out.Close()
		os.Remove(tmp)
		return "", fmt.Errorf("%s: %w", T("err.dotnetDownload"), err)
	}
	out.Close()
	if hex.EncodeToString(h.Sum(nil)) != d.sha256 {
		os.Remove(tmp)
		return "", fmt.Errorf("%s: SHA-256", T("err.dotnetDownload"))
	}
	return dest, os.Rename(tmp, dest)
}

func fileSHA256(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
