package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/1xxalexx1/shed/internal/smf"
)

// exportMIDI is :export midi [path].
func (m *Model) exportMIDI(args []string) {
	path := filepath.Join(m.dir, "renders", m.proj.Name+".mid")
	if len(args) > 0 {
		path = strings.Join(args, " ")
	}
	if m.proj.Length() <= 0 {
		m.status = "Nothing to export: the project has no clips."
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		m.status = "Couldn't export: " + err.Error()
		return
	}
	f := m.proj.MIDI()
	if err := f.WriteFile(path); err != nil {
		m.status = "Couldn't export: " + err.Error()
		return
	}
	m.status = fmt.Sprintf("Exported %s (%d tracks, drums on channel 10).", path, len(f.Tracks))
}

// importMIDI is :import file.mid.
func (m *Model) importMIDI(path string) {
	if strings.HasPrefix(path, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(h, path[2:])
		}
	}
	f, err := smf.ReadFile(path)
	if err != nil {
		m.status = "Couldn't import " + path + ": " + err.Error()
		return
	}
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	added, err := m.proj.ImportMIDI(f, base)
	if err != nil {
		m.status = "Couldn't import " + path + ": " + err.Error()
		return
	}
	m.syncEngine()
	m.dirty = true
	m.sel = len(m.proj.Tracks) - 1
	m.status = fmt.Sprintf("Imported %d tracks: %s.", len(added), strings.Join(added, ", "))
	if d := f.BPM - m.proj.BPM; d > 0.5 || d < -0.5 {
		m.status += fmt.Sprintf(" The file is at %g BPM; :bpm %g to match.", float64(int(f.BPM*10+0.5))/10, float64(int(f.BPM*10+0.5))/10)
	}
}
