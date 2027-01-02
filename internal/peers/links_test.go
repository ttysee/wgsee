package peers

import (
	"os"
	"path/filepath"
	"testing"
)

// The config directory may belong to a container: see conf.LoadIn.

func TestChangesDoNotLeaveTheConfigDirectory(t *testing.T) {
	e := newEnv(t)
	before := e.readConf()
	out := filepath.Join(t.TempDir(), "wg0.conf")
	if err := os.WriteFile(out, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(e.conf); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(out, e.conf); err != nil {
		t.Fatal(err)
	}
	if err := e.store.Toggle(e.phone.String()); err == nil {
		t.Fatal("Toggle followed a link")
	}
	if err := e.store.Delete(e.phone.String()); err == nil {
		t.Fatal("Delete followed a link")
	}
	if _, _, err := e.add("new", e.srvPub.String()); err == nil {
		t.Fatal("Add followed a link")
	}
	if b, _ := os.ReadFile(out); string(b) != before {
		t.Fatal("a file outside the directory was changed")
	}
	if exists(filepath.Join(e.dir, "peer_new")) {
		t.Fatal("files of the refused peer were left")
	}
	if len(e.kernel.calls) != 0 {
		t.Fatal("the interface was changed")
	}
}

// Another process swaps the new folder or file for a link while wgsee works.
func TestClientFilesFollowNoLinks(t *testing.T) {
	dir, out := t.TempDir(), t.TempDir()
	target := filepath.Join(out, "target")
	if err := os.WriteFile(target, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Store{Dir: dir}.clientFiles()
	if err != nil {
		t.Fatal(err)
	}
	defer c.root.Close()
	for name, to := range map[string]string{"folder": out, "file": target} {
		if err := os.Symlink(to, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"folder/new", "folder/target", "file"} {
		if err := c.write(name, "secret", 0o600); err == nil {
			t.Errorf("%s was written through a link", name)
		}
	}
	if b, _ := os.ReadFile(target); string(b) != "x" || exists(filepath.Join(out, "new")) {
		t.Fatal("something outside the directory was changed")
	}
}
