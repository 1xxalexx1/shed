package ui

import (
	"strings"

	"github.com/1xxalexx1/shed/internal/config"
)

// WithConfig applies the user's settings file; path is where :theme saves.
func (m Model) WithConfig(c config.Config, path string) Model {
	m.cfg, m.cfgPath = c, path
	if c.Theme != "" {
		if err := SetTheme(c.Theme); err != nil {
			m.status = "Settings: " + err.Error()
		}
	}
	if c.Metronome != nil {
		m.rec.metro = *c.Metronome
		if m.rec.metro {
			m.setMetro(true)
		}
	}
	if c.CountIn != nil {
		m.rec.countBars = *c.CountIn
	}
	if c.Quantize != "" {
		keep := m.status
		m.recCommand([]string{"quantize", c.Quantize})
		m.status = keep
	}
	return m
}

// themeCommand is :theme [NAME]: list, or switch and remember.
func (m *Model) themeCommand(f []string) {
	if len(f) < 2 {
		var names []string
		for _, n := range ThemeNames() {
			d := n + " (" + themes[n].Desc + ")"
			if n == themeName {
				d = "[" + d + "]"
			}
			names = append(names, d)
		}
		m.status = "Themes: " + strings.Join(names, ", ") + ". :theme NAME switches."
		return
	}
	if err := SetTheme(f[1]); err != nil {
		m.status = err.Error()
		return
	}
	m.cfg.Theme = themeName
	if m.cfgPath == "" {
		m.status = "Theme " + themeName + "."
		return
	}
	if err := config.Save(m.cfgPath, m.cfg); err != nil {
		m.status = "Theme " + themeName + " (couldn't save it: " + err.Error() + ")."
		return
	}
	m.status = "Theme " + themeName + ", saved to " + m.cfgPath + "."
}
