package backend

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func touch(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestResolveCompanionExeSquirrel(t *testing.T) {
	dir := t.TempDir()
	launcher := filepath.Join(dir, "Wand.exe")
	touch(t, launcher)
	touch(t, filepath.Join(dir, "Update.exe"))
	touch(t, filepath.Join(dir, "app-12.9.0", "Wand.exe"))
	touch(t, filepath.Join(dir, "app-12.77.0", "Wand.exe"))
	touch(t, filepath.Join(dir, "app-13.0.0", "Other.exe")) // più recente ma senza l'exe
	if err := os.MkdirAll(filepath.Join(dir, "app-broken"), 0o755); err != nil {
		t.Fatal(err)
	}

	got := resolveCompanionExe(launcher)
	want := filepath.Join(dir, "app-12.77.0", "Wand.exe")
	if got != want {
		t.Fatalf("resolveCompanionExe = %q, want %q", got, want)
	}
}

func TestResolveCompanionExeCaseInsensitive(t *testing.T) {
	dir := t.TempDir()
	touch(t, filepath.Join(dir, "Update.exe"))
	touch(t, filepath.Join(dir, "app-1.2.3", "wand.EXE"))

	got := resolveCompanionExe(filepath.Join(dir, "Wand.exe"))
	want := filepath.Join(dir, "app-1.2.3", "wand.EXE")
	if got != want {
		t.Fatalf("resolveCompanionExe = %q, want %q", got, want)
	}
}

func TestResolveCompanionExeNotSquirrel(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "HunterPie.exe")
	touch(t, exe)
	touch(t, filepath.Join(dir, "app-1.0.0", "HunterPie.exe")) // niente Update.exe

	if got := resolveCompanionExe(exe); got != exe {
		t.Fatalf("resolveCompanionExe = %q, want unchanged %q", got, exe)
	}
}

func TestCompanionArgs(t *testing.T) {
	inPrefix := "/home/u/.local/share/Steam/steamapps/compatdata/1/pfx/drive_c/users/steamuser/AppData/Local/Wand/app-12.77.0/Wand.exe"
	if got := companionArgs(inPrefix); !reflect.DeepEqual(got, []string{"--disable-remote-fonts"}) {
		t.Fatalf("Wand in prefix args = %v", got)
	}

	portable := "/home/u/Documenti/Wand/app-12.77.0/Wand.exe"
	want := []string{"--disable-remote-fonts", `--user-data-dir=Z:\home\u\Documenti\Wand\UserData`}
	if got := companionArgs(portable); !reflect.DeepEqual(got, want) {
		t.Fatalf("portable Wand args = %v, want %v", got, want)
	}

	if got := companionArgs(`/x/HunterPie.exe`); got != nil {
		t.Fatalf("HunterPie args = %v, want none", got)
	}
}
