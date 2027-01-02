package conf

import (
	"strings"
	"testing"
)

const above = `[Interface]
Address = 10.0.0.1/24

### Client alice
[Peer]
PublicKey = A=
AllowedIPs = 10.0.0.2/32

### Client bob
[Peer]
PublicKey = B=
AllowedIPs = 10.0.0.3/32`

func TestPeerNames(t *testing.T) {
	for name, c := range map[string]struct{ src, a, b string }{
		"above":                  {above, "Client alice", "Client bob"},
		"above, no empty line":   {"[Peer]\nPublicKey = A=\n# bob\n[Peer]\nPublicKey = B=", "", "bob"},
		"inside":                 {"[Peer]\n# alice\nPublicKey = A=\n\n[Peer]\n# bob\nPublicKey = B=", "alice", "bob"},
		"inside wins":            {"# laptops\n[Peer]\n# alice\nPublicKey = A=\n\n# phones\n[Peer]\n# bob\nPublicKey = B=", "alice", "bob"},
		"the nearest line":       {"[Interface]\n\n# laptops\n# alice\n[Peer]\nPublicKey = A=\n\n# phones\n# bob\n[Peer]\nPublicKey = B=", "alice", "bob"},
		"after the settings":     {"[Peer]\nPublicKey = A=\n# alice\n\n[Peer]\nPublicKey = B=", "alice", ""},
		"apart: nobody's name":   {"[Peer]\nPublicKey = A=\n\n# bob\n\n[Peer]\nPublicKey = B=", "", ""},
		"a setting is no name":   {"[Peer]\nPublicKey = A=\n#PersistentKeepalive = 25\n[Peer]\nPublicKey = B=", "", ""},
		"disabled, name above":   {"### alice\n#off# [Peer]\n#off# PublicKey = A=\n\n### bob\n#off# [Peer]\n#off# PublicKey = B=", "", "bob"},
		"first line of the file": {"# alice\n[Peer]\nPublicKey = A=\n\n# bob\n[Peer]\nPublicKey = B=", "", "bob"},
	} {
		t.Run(name, func(t *testing.T) {
			f := parse(c.src)
			a, _ := f.Find("A=")
			b, _ := f.Find("B=")
			if a.Name != c.a || b.Name != c.b {
				t.Errorf("got %q and %q, want %q and %q", a.Name, b.Name, c.a, c.b)
			}
		})
	}
}

func TestChangesLeaveTheNeighboursCommentAlone(t *testing.T) {
	f := parse(above)
	a, _ := f.Find("A=")
	f.Toggle(a)
	got := strings.Join(f.lines, "\n")
	if strings.Contains(got, "#off# ###") {
		t.Fatalf("a comment above a block was marked:\n%s", got)
	}
	a, _ = f.Find("A=")
	b, _ := f.Find("B=")
	if a.Name != "Client alice" || b.Name != "Client bob" || b.Disabled {
		t.Fatalf("after disable: %+v %+v", a, b)
	}
	f.Toggle(a)
	if got := strings.Join(f.lines, "\n"); got != above {
		t.Fatalf("round trip changed the file:\n%s", got)
	}

	a, _ = f.Find("A=")
	f.Remove(a)
	want := "[Interface]\nAddress = 10.0.0.1/24\n\n### Client bob\n[Peer]\nPublicKey = B=\nAllowedIPs = 10.0.0.3/32"
	if got := strings.Join(f.lines, "\n"); got != want {
		t.Fatalf("after delete:\n%s", got)
	}
}

func TestDeleteKeepsACommentThatStandsApart(t *testing.T) {
	f := parse("[Peer]\nPublicKey = A=\n\n# phones\n\n[Peer]\nPublicKey = B=")
	a, _ := f.Find("A=")
	f.Remove(a)
	if got := strings.Join(f.lines, "\n"); got != "# phones\n\n[Peer]\nPublicKey = B=" {
		t.Fatalf("got:\n%s", got)
	}
}

// wgsee up to 0.3.1 marked the comment of the next peer too. Enabling the peer
// must bring that comment back, and the next peer has its name meanwhile.
func TestEnableRestoresWhatAnOlderVersionDisabled(t *testing.T) {
	old := strings.Replace(above, `[Peer]
PublicKey = A=
AllowedIPs = 10.0.0.2/32

### Client bob`, `#off# [Peer]
#off# PublicKey = A=
#off# AllowedIPs = 10.0.0.2/32

#off# ### Client bob`, 1)
	f := parse(old)
	a, _ := f.Find("A=")
	b, _ := f.Find("B=")
	if a.Name != "Client alice" || b.Name != "Client bob" {
		t.Fatalf("names: %q %q", a.Name, b.Name)
	}
	f.Toggle(a)
	if got := strings.Join(f.lines, "\n"); got != above {
		t.Fatalf("got:\n%s", got)
	}
}
