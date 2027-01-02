package conf

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// wgsee runs as root on directories that a container can write to. A link put
// there must not make it write anywhere else.

func victim(t *testing.T) (path string, untouched func()) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "victim")
	if err := os.WriteFile(path, []byte(sample+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path, func() {
		t.Helper()
		if b, _ := os.ReadFile(path); string(b) != sample+"\n" {
			t.Fatalf("a file outside the directory was written:\n%s", b)
		}
	}
}

func toggled(t *testing.T, load func() (*File, error)) *File {
	t.Helper()
	f, err := load()
	if err != nil {
		t.Fatal(err)
	}
	p, _ := f.Find("A=")
	f.Toggle(p)
	return f
}

func TestBackupReplacesALink(t *testing.T) {
	for name, in := range map[string]bool{"Load": false, "LoadIn": true} {
		t.Run(name, func(t *testing.T) {
			path := write(t, sample+"\n")
			out := filepath.Join(t.TempDir(), "victim")
			if err := os.WriteFile(out, []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(out, path+".bak"); err != nil {
				t.Fatal(err)
			}
			f := toggled(t, func() (*File, error) {
				if in {
					return LoadIn(filepath.Dir(path), path)
				}
				return Load(path)
			})
			if err := f.Save(); err != nil {
				t.Fatal(err)
			}
			if b, _ := os.ReadFile(out); string(b) != "x" {
				t.Fatalf("the backup was written through the link: %q", b)
			}
			if st, _ := os.Lstat(path + ".bak"); !st.Mode().IsRegular() || st.Mode().Perm() != 0o600 {
				t.Fatalf("the backup is %v", st.Mode())
			}
		})
	}
}

func TestSaveDoesNotLeaveTheDirectory(t *testing.T) {
	t.Run("the config is a link", func(t *testing.T) {
		dir := t.TempDir()
		out, untouched := victim(t)
		path := filepath.Join(dir, "wg0.conf")
		if err := os.Symlink(out, path); err != nil {
			t.Fatal(err)
		}
		f := toggled(t, func() (*File, error) { return LoadIn(dir, path) })
		if err := f.Save(); err == nil || !strings.Contains(err.Error(), "a link leads out of") {
			t.Fatalf("got %v", err)
		}
		if err := f.Rollback(); err == nil {
			t.Fatal("Rollback followed the link")
		}
		untouched()
	})
	t.Run("its directory is a link", func(t *testing.T) {
		dir := t.TempDir()
		out, untouched := victim(t)
		if err := os.Symlink(filepath.Dir(out), filepath.Join(dir, "wg_confs")); err != nil {
			t.Fatal(err)
		}
		f := toggled(t, func() (*File, error) { return LoadIn(dir, filepath.Join(dir, "wg_confs", "victim")) })
		if err := f.Save(); err == nil {
			t.Fatal("Save followed the link")
		}
		if _, err := os.Lstat(out + ".bak"); err == nil {
			t.Fatal("a backup was written outside the directory")
		}
		untouched()
	})
}

// The administrator's own /etc/wireguard may hold a link, and that keeps working.
func TestSaveThroughATrustedLink(t *testing.T) {
	real := write(t, sample+"\n")
	path := filepath.Join(t.TempDir(), "wg0.conf")
	if err := os.Symlink(real, path); err != nil {
		t.Fatal(err)
	}
	f := toggled(t, func() (*File, error) { return Load(path) })
	if err := f.Save(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(real); !strings.Contains(string(b), off) {
		t.Fatal("the change is not in the file")
	}
	if b, _ := os.ReadFile(path + ".bak"); string(b) != sample+"\n" {
		t.Fatal("no backup next to the link")
	}
}
