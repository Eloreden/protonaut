package backend

import (
	"strings"
	"testing"
)

func TestHostEnvStripsAppImage(t *testing.T) {
	t.Setenv("APPDIR", "/tmp/.mount_abc")
	t.Setenv("APPIMAGE", "/home/u/Protonaut.AppImage")
	t.Setenv("XDG_DATA_DIRS", "/tmp/.mount_abc/usr/share:/usr/local/share:/usr/share")
	t.Setenv("GTK_PATH", "/tmp/.mount_abc/usr/lib/gtk-3.0")
	t.Setenv("HOME", "/home/u")

	env := map[string]string{}
	for _, kv := range hostEnv() {
		k, v, _ := strings.Cut(kv, "=")
		env[k] = v
	}
	if _, ok := env["APPDIR"]; ok {
		t.Error("APPDIR not removed")
	}
	if _, ok := env["APPIMAGE"]; ok {
		t.Error("APPIMAGE not removed")
	}
	if _, ok := env["GTK_PATH"]; ok {
		t.Error("GTK_PATH inside APPDIR not removed")
	}
	if got := env["XDG_DATA_DIRS"]; got != "/usr/local/share:/usr/share" {
		t.Errorf("XDG_DATA_DIRS = %q", got)
	}
	if env["HOME"] != "/home/u" {
		t.Error("HOME lost")
	}
}
