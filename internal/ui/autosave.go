package ui

import (
	"os"
	"path/filepath"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/1xxalexx1/shed/internal/project"
)

const autosaveEvery = 60 * time.Second

type autosaveMsg struct{}

func autosaveTick() tea.Cmd {
	return tea.Tick(autosaveEvery, func(time.Time) tea.Msg { return autosaveMsg{} })
}

func autosaveDir(dir string) string { return filepath.Join(dir, ".autosave") }

// autosave writes a copy of the project to dir/.autosave when there are
// unsaved changes. Songs that were never saved are skipped, so autosave
// never creates a half-made project directory.
func (m *Model) autosave() {
	if !m.dirty || m.dir == "" {
		return
	}
	if _, err := os.Stat(filepath.Join(m.dir, "project.toml")); err != nil {
		return
	}
	c := m.proj.Clone()
	if err := c.Save(autosaveDir(m.dir)); err != nil {
		m.status = "Autosave failed: " + err.Error()
	}
}

func clearAutosave(dir string) { os.RemoveAll(autosaveDir(dir)) }

// AutosaveNewer reports whether dir has an autosave newer than its saved
// project.
func AutosaveNewer(dir string) bool {
	a, err := os.Stat(filepath.Join(autosaveDir(dir), "project.toml"))
	if err != nil {
		return false
	}
	s, err := os.Stat(filepath.Join(dir, "project.toml"))
	return err != nil || a.ModTime().After(s.ModTime())
}

// recover loads the autosave as an undoable edit.
func (m *Model) recover() {
	if !AutosaveNewer(m.dir) {
		m.status = "No newer autosave to recover."
		return
	}
	p, err := project.Load(autosaveDir(m.dir))
	if err != nil {
		m.status = "Couldn't read autosave: " + err.Error()
		return
	}
	p.Dir = m.dir
	m.hist.push(m.proj)
	m.restore(p)
	m.status = "Recovered the autosave. :w to keep it, ctrl+z to go back."
}
