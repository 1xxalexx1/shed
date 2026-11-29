package ui

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// commandNames are the : commands offered by tab completion.
var commandNames = []string{"bpm", "clip", "countin", "export", "humanize", "inst", "import", "key", "loop", "mark", "metro", "midi", "name", "q", "q!", "quantize", "recover", "redo", "sample", "sig", "snap", "theme", "track", "transpose", "tutorial", "undo", "w", "wq"}

// completion is the state of an in-progress tab completion: repeated tabs
// cycle through cands, replacing the last word of the line.
type completion struct {
	base  string // the line before the word being completed
	cands []string
	i     int
}

// candidates returns completions for the last word of line. Directory
// candidates end in "/" and do not get a trailing space.
func candidates(line string, patterns []string) (base string, word string, out []string) {
	f := strings.Fields(line)
	if strings.HasSuffix(line, " ") || len(f) == 0 {
		f = append(f, "")
	}
	word = f[len(f)-1]
	base = line[:len(line)-len(word)]
	var pool []string
	switch {
	case len(f) == 1:
		pool = commandNames
	case len(f) == 2 && f[0] == "theme":
		pool = ThemeNames()
	case len(f) == 2 && f[0] == "track":
		pool = []string{"add", "rename", "rm"}
	case len(f) == 3 && f[0] == "track" && f[1] == "add":
		pool = []string{"audio", "drums", "fm", "pad", "pluck", "sampler", "wave"}
	case len(f) == 2 && f[0] == "metro":
		pool = []string{"off", "on"}
	case len(f) == 2 && f[0] == "quantize":
		pool = []string{"1/16", "1/32", "1/4", "1/8", "off"}
	case len(f) == 2 && f[0] == "clip":
		pool = patterns
	case len(f) == 2 && f[0] == "inst":
		pool = []string{"fm", "pad", "pluck", "wave"}
	case len(f) == 2 && f[0] == "export":
		pool = append([]string{"loop", "midi", "stems"}, paths(word, ".wav")...)
	case len(f) >= 2 && f[0] == "import":
		arg := strings.TrimLeft(line[len("import"):], " ")
		base, word = line[:len(line)-len(arg)], arg
		return base, word, append(paths(arg, ".mid"), paths(arg, ".midi")...)
	case len(f) >= 2 && f[0] == "sample":
		// Paths may contain spaces: complete the whole argument.
		arg := strings.TrimLeft(line[len("sample"):], " ")
		base, word = line[:len(line)-len(arg)], arg
		return base, word, paths(arg, ".wav")
	case len(f) == 2 && f[0] == "w":
		pool = paths(word, ".shed")
		for i, p := range pool {
			// A .shed project is a directory, but :w wants it as a name.
			if strings.HasSuffix(p, ".shed/") {
				pool[i] = strings.TrimSuffix(p, "/")
			}
		}
	}
	for _, c := range pool {
		if strings.HasPrefix(c, word) {
			out = append(out, c)
		}
	}
	return base, word, out
}

// paths lists files with extension ext (and directories) that complete
// prefix. "~/" is kept as typed.
func paths(prefix, ext string) []string {
	dir, file := filepath.Split(prefix)
	look := dir
	if strings.HasPrefix(look, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			look = filepath.Join(h, look[2:])
		}
	}
	if look == "" {
		look = "."
	}
	ents, err := os.ReadDir(look)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range ents {
		n := e.Name()
		if !strings.HasPrefix(n, file) || (strings.HasPrefix(n, ".") && !strings.HasPrefix(file, ".")) {
			continue
		}
		isDir := e.IsDir()
		if e.Type()&os.ModeSymlink != 0 {
			if st, err := os.Stat(filepath.Join(look, n)); err == nil {
				isDir = st.IsDir()
			}
		}
		switch {
		case isDir:
			out = append(out, dir+n+"/")
		case strings.EqualFold(filepath.Ext(n), ext):
			out = append(out, dir+n)
		}
	}
	sort.Strings(out)
	return out
}

func commonPrefix(ss []string) string {
	p := ss[0]
	for _, s := range ss[1:] {
		for !strings.HasPrefix(s, p) {
			p = p[:len(p)-1]
		}
	}
	return p
}

func finish(c string) string {
	if strings.HasSuffix(c, "/") {
		return c
	}
	return c + " "
}

// tabComplete completes the command line: one match is filled in, several
// are filled to their common prefix, and further tabs cycle through them.
func (m *Model) tabComplete() {
	if c := &m.comp; len(c.cands) > 1 {
		c.i = (c.i + 1) % len(c.cands)
		m.cmdBuf = c.base + c.cands[c.i]
		return
	}
	pats := make([]string, 0, len(m.proj.Patterns))
	for n := range m.proj.Patterns {
		pats = append(pats, n)
	}
	sort.Strings(pats)
	base, word, cands := candidates(m.cmdBuf, pats)
	m.comp = completion{}
	switch len(cands) {
	case 0:
		return
	case 1:
		m.cmdBuf = base + finish(cands[0])
		return
	}
	if p := commonPrefix(cands); len(p) > len(word) {
		m.cmdBuf = base + p
		m.comp = completion{base: base, cands: cands, i: -1}
		return
	}
	m.comp = completion{base: base, cands: cands, i: 0}
	m.cmdBuf = base + cands[0]
}
