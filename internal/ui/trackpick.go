package ui

import (
	"strings"
)

// trackKinds are the choices in the new-track picker (N).
var trackKinds = []struct{ kind, label, desc string }{
	{"pluck", "Synth (pluck)", "bass, leads, keys"},
	{"pad", "Pad", "slow, wide, chorused"},
	{"fm", "FM", "bells, e-piano, metallic bass"},
	{"wave", "Wavetable", "2 morphing oscillators, unison, mod matrix"},
	{"drums", "Drums", "drum machine with a step grid"},
	{"sampler", "Sampler", "plays a WAV you load with :sample"},
	{"audio", "Audio", "record your mic or instrument, or place WAVs"},
}

type trackPick struct{ i int }

func (m *Model) openTrackPick() {
	m.tp = trackPick{}
	m.edKind, m.focus = edTrackPick, focusEditor
}

func (m *Model) trackPickKey(k string) bool {
	switch k {
	case "up", "k":
		m.tp.i = max(0, m.tp.i-1)
	case "down", "j":
		m.tp.i = min(len(trackKinds)-1, m.tp.i+1)
	case "enter":
		m.trackCommand([]string{"add", trackKinds[m.tp.i].kind})
		m.edKind, m.focus = edNone, focusArrange
	case "esc":
		m.edKind, m.focus = edNone, focusArrange
	default:
		return false
	}
	return true
}

func (m *Model) trackPickView(w, h int) string {
	lines := []string{pad(sTitle.Render("New track")+sMuted.Render("   j/k choose · enter add · esc cancel"), w)}
	for i, k := range trackKinds {
		st := sText
		if i == m.tp.i {
			st = sSel
		}
		lines = append(lines, pad("  "+st.Render(pad(k.label, 16))+"  "+sMuted.Render(k.desc), w))
	}
	for len(lines) < h {
		lines = append(lines, strings.Repeat(" ", w))
	}
	return strings.Join(lines[:h], "\n")
}
