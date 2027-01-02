// Package conf edits [Peer] blocks of a wg-quick config without touching the rest.
//
// A disabled peer is not deleted: every line of its block gets the marker
// "#off# " in front, so wg-quick ignores it and Toggle can bring it back
// byte for byte.
package conf

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
)

const off = "#off#"

// ErrChanged means the file was modified by someone else after Load.
var ErrChanged = errors.New("config changed on disk since it was read; try again")

// Peer is one [Peer] block.
type Peer struct {
	Key, PSK   string
	AllowedIPs []string
	Name       string // a plain comment of the block or right above it, e.g. "peer_phone"
	Disabled   bool
	head       int // first of the comment lines right above [Peer], or start
	start, end int
	nameAt     int // the line Name comes from
}

// File is a wg-quick config held in memory as a list of lines.
type File struct {
	Path  string
	dir   string // changes never leave this directory; "" when Path is trusted
	lines []string
	orig  []byte // exactly what Load read: backup, conflict check, rollback
}

// Load reads path.
func Load(path string) (*File, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return &File{Path: path, orig: b, lines: strings.Split(strings.TrimRight(string(b), "\n"), "\n")}, nil
}

// LoadIn is Load for a file in a directory that others can write to, such as
// the config directory of a container. Save and Rollback refuse a path that a
// link leads out of dir: wgsee runs as root and would overwrite any file there.
func LoadIn(dir, path string) (*File, error) {
	f, err := Load(path)
	if err != nil {
		return nil, err
	}
	f.dir = dir
	return f, nil
}

// split removes the "#off#" marker and the surrounding blanks from a line.
func split(line string) (payload string, disabled bool) {
	t := strings.TrimSpace(line)
	if rest, ok := strings.CutPrefix(t, off); ok {
		return strings.TrimSpace(rest), true
	}
	return t, false
}

// comment returns the text of a comment line. A commented-out setting, which
// has a "=", is not one.
func comment(payload string) (string, bool) {
	c, ok := strings.CutPrefix(payload, "#")
	if !ok || strings.Contains(c, "=") {
		return "", false
	}
	return strings.TrimSpace(strings.TrimLeft(c, "#")), true
}

// above looks at the comment lines right above the header in line i, down to
// the header before it in line prev. name is the nearest one that says
// something, run the first of them, and head the first that belongs to the
// block below. wgsee up to 0.3.1 took these lines for the end of the block
// before: if it disabled that block, they carry its marker and stay with it,
// so that enabling it brings them back.
func (f *File) above(i, prev int) (name string, head, run int) {
	head, run = i, i
	_, headerOff := split(f.lines[i])
	mine := true
	for j := i - 1; j > prev; j-- {
		t, dis := split(f.lines[j])
		c, ok := comment(t)
		if !ok {
			return name, head, run
		}
		if name == "" {
			name = c
		}
		run = j
		if mine = mine && (!dis || headerOff); mine {
			head = j
		}
	}
	return "", i, i // nothing but comments since the last header: they belong to that one
}

// Peers returns all [Peer] blocks, enabled and disabled.
func (f *File) Peers() []Peer {
	var out []Peer
	in := false
	header := -1      // the last line with a [section]
	settings := false // the block has a setting already
	apart := false    // and an empty line after it: a comment there is not its name
	over := false     // and such a comment: the block ends before it, unless a setting follows
	for i, l := range f.lines {
		t, dis := split(l)
		if strings.HasPrefix(t, "[") {
			isPeer := strings.EqualFold(t, "[Peer]")
			name, head, run := "", i, i
			if isPeer {
				name, head, run = f.above(i, header)
			}
			if in { // the lines above this header are not part of the block before
				p := &out[len(out)-1]
				p.end = min(p.end, head)
				if p.Name != "" && p.nameAt >= run {
					p.Name = ""
				}
			}
			if in = isPeer; in {
				out = append(out, Peer{Disabled: dis, Name: name, nameAt: run, head: head, start: i, end: i + 1})
			}
			header, settings, apart, over = i, false, false, false
			continue
		}
		if !in {
			continue
		}
		p := &out[len(out)-1]
		if t == "" {
			apart = settings
			if !over {
				p.end = i + 1
			}
			continue
		}
		if c, ok := comment(t); ok {
			if c != "" && !apart && p.nameAt <= p.start { // a name inside the block wins
				p.Name, p.nameAt = c, i
			}
			if over = over || apart && !dis; !over {
				p.end = i + 1
			}
			continue
		}
		p.end, over = i+1, false
		if strings.HasPrefix(t, "#") {
			continue
		}
		k, v, ok := strings.Cut(t, "=")
		if !ok {
			continue
		}
		settings, apart = true, false
		v, _, _ = strings.Cut(v, "#")
		v = strings.TrimSpace(v)
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "publickey":
			p.Key = v
		case "presharedkey":
			p.PSK = v
		case "allowedips":
			for _, a := range strings.Split(v, ",") {
				if a = strings.TrimSpace(a); a != "" {
					p.AllowedIPs = append(p.AllowedIPs, a)
				}
			}
		}
	}
	return out
}

// InterfaceAddrs returns the Address entries of the [Interface] section.
// An address without a prefix length is returned as a host prefix (/32, /128).
func (f *File) InterfaceAddrs() []netip.Prefix {
	var out []netip.Prefix
	in := false
	for _, l := range f.lines {
		t, dis := split(l)
		if strings.HasPrefix(t, "[") {
			in = !dis && strings.EqualFold(t, "[Interface]")
			continue
		}
		k, v, ok := strings.Cut(t, "=")
		if !in || !ok || !strings.EqualFold(strings.TrimSpace(k), "Address") {
			continue
		}
		v, _, _ = strings.Cut(v, "#")
		for _, a := range strings.Split(v, ",") {
			if p, err := ParsePrefix(a); err == nil {
				out = append(out, p)
			}
		}
	}
	return out
}

// ParsePrefix accepts "10.0.0.2/32" and the bare "10.0.0.2" that wg-quick
// also allows (meaning a single host).
func ParsePrefix(s string) (netip.Prefix, error) {
	s = strings.TrimSpace(s)
	if strings.Contains(s, "/") {
		return netip.ParsePrefix(s)
	}
	a, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Prefix{}, err
	}
	return netip.PrefixFrom(a, a.BitLen()), nil
}

// Find returns the peer with the given public key.
func (f *File) Find(key string) (Peer, bool) {
	for _, p := range f.Peers() {
		if p.Key == key {
			return p, true
		}
	}
	return Peer{}, false
}

// Toggle comments a peer block out, or back in. A comment above the block
// stays as it is. Obtain p from Peers or Find after the last Remove: line
// numbers shift when a block is removed.
func (f *File) Toggle(p Peer) {
	for i := p.start; i < p.end; i++ {
		switch {
		case p.Disabled:
			f.lines[i] = enable(f.lines[i])
		case strings.TrimSpace(f.lines[i]) != "":
			f.lines[i] = off + " " + f.lines[i]
		}
	}
}

func enable(line string) string {
	body := strings.TrimLeft(line, " \t")
	indent := line[:len(line)-len(body)]
	rest, ok := strings.CutPrefix(body, off)
	if !ok {
		return line
	}
	return indent + strings.TrimPrefix(rest, " ")
}

// Remove deletes a peer block and the comment right above it. Empty
// lines it leaves at the end of the file are dropped too, so Append followed by
// Remove restores the file exactly.
func (f *File) Remove(p Peer) {
	f.lines = append(f.lines[:p.head], f.lines[p.end:]...)
	for n := len(f.lines); n > 1 && strings.TrimSpace(f.lines[n-1]) == ""; n-- {
		f.lines = f.lines[:n-1]
	}
}

// Append adds a block at the end, separated by an empty line.
func (f *File) Append(block ...string) { f.lines = append(append(f.lines, ""), block...) }

func (f *File) bytes() []byte { return []byte(strings.Join(f.lines, "\n") + "\n") }

// Save writes the changes. It refuses (ErrChanged) when the file was modified
// since Load, keeps what Load read in <path>.bak, and rewrites the file in
// place, without rename: it may be bind-mounted into a container on its own,
// and owner and mode must stay. A failed write restores the old content.
func (f *File) Save() error {
	root, name, err := f.open()
	if err != nil {
		return err
	}
	defer root.Close()
	cur, err := root.ReadFile(name)
	if err != nil {
		return f.explain(err)
	}
	if !bytes.Equal(cur, f.orig) {
		return ErrChanged
	}
	if err := f.backup(); err != nil {
		return err
	}
	if err := writeSync(root, name, f.bytes()); err != nil {
		_ = writeSync(root, name, f.orig)
		return f.explain(err)
	}
	return nil
}

// Rollback puts back the content that Load read.
func (f *File) Rollback() error {
	root, name, err := f.open()
	if err != nil {
		return err
	}
	defer root.Close()
	return f.explain(writeSync(root, name, f.orig))
}

// open returns the directory that changes must not leave, and the file in it.
func (f *File) open() (*os.Root, string, error) {
	if f.dir != "" {
		return openIn(f.dir, f.Path)
	}
	real, err := filepath.EvalSymlinks(f.Path) // a link the administrator made
	if err != nil {
		return nil, "", err
	}
	return openIn(filepath.Dir(real), real)
}

func openIn(dir, path string) (*os.Root, string, error) {
	name, err := filepath.Rel(dir, path)
	if err != nil {
		return nil, "", err
	}
	root, err := os.OpenRoot(dir)
	return root, name, err
}

// backup writes what Load read to <path>.bak. An old backup is removed first
// and the new one must not exist: whatever lies there, a link for example, is
// replaced and never written through.
func (f *File) backup() error {
	path := f.Path + ".bak"
	dir := f.dir
	if dir == "" {
		dir = filepath.Dir(path)
	}
	root, name, err := openIn(dir, path)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return f.explain(err)
	}
	w, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return f.explain(err)
	}
	_, err = w.Write(f.orig)
	return errors.Join(err, w.Close())
}

// explain adds what to do to the short error of os.Root.
func (f *File) explain(err error) error {
	if err != nil && strings.Contains(err.Error(), "path escapes") {
		return fmt.Errorf("%s: a link leads out of %s, and wgsee does not write through it: %w", f.Path, f.dir, err)
	}
	return err
}

func writeSync(root *os.Root, name string, b []byte) error {
	w, err := root.OpenFile(name, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return err
	}
	if _, err := w.Write(b); err != nil {
		w.Close()
		return err
	}
	if err := w.Sync(); err != nil {
		w.Close()
		return err
	}
	return w.Close()
}
