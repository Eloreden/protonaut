package backend

import (
	"archive/zip"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func writeZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
}

func TestInstallNupkg(t *testing.T) {
	dir := t.TempDir()
	pkg := filepath.Join(dir, "WeMod-11.6.0-full.nupkg")
	writeZip(t, pkg, map[string]string{
		"WeMod.nuspec":                       `<?xml version="1.0"?><package><metadata><id>WeMod</id><version>11.6.0</version></metadata></package>`,
		"lib/net45/WeMod.exe":                "exe",
		"lib/net45/Squirrel.exe":             "squirrel",
		"lib/net45/resources/app.asar":       "asar",
		"[Content_Types].xml":                "x",
		"package/services/metadata/core.xml": "x",
	})
	dest := filepath.Join(dir, "Documenti")
	res, err := installNupkg(pkg, dest)
	if err != nil {
		t.Fatal(err)
	}
	app := filepath.Join(dest, "WeMod", "app-11.6.0")
	if !reflect.DeepEqual(res.Dirs, []string{app}) {
		t.Fatalf("dirs = %v", res.Dirs)
	}
	if _, err := os.Stat(filepath.Join(app, "resources", "app.asar")); err != nil {
		t.Fatal("app.asar non estratto")
	}
	if _, err := os.Stat(filepath.Join(app, "WeMod.nuspec")); err == nil {
		t.Fatal("estratto anche il manifest")
	}
	want := []string{filepath.Join(app, "WeMod.exe")}
	if !reflect.DeepEqual(res.Exes, want) {
		t.Fatalf("exes = %v, want %v", res.Exes, want)
	}
	// il companion punta a app-11.6.0/WeMod.exe: dati utente in <dest>/WeMod/UserData
	args := companionArgs(filepath.Join(app, "WeMod.exe"))
	if len(args) != 2 || args[1] != "--user-data-dir="+toWinePath(filepath.Join(dest, "WeMod", "UserData")) {
		t.Fatalf("args = %v", args)
	}
}

func TestInstallNupkgZipSlip(t *testing.T) {
	dir := t.TempDir()
	pkg := filepath.Join(dir, "evil.nupkg")
	writeZip(t, pkg, map[string]string{
		"Evil.nuspec":          `<package><metadata><id>Evil</id><version>1.0.0</version></metadata></package>`,
		"lib/net45/../../../x": "x",
		"lib/net45/ok.exe":     "x",
	})
	if _, err := installNupkg(pkg, filepath.Join(dir, "out")); err == nil {
		t.Fatal("zip slip non bloccato")
	}
}
