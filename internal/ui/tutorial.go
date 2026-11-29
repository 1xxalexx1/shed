package ui

import (
	"fmt"
)

// tutorial is the guided tour (:tutorial). Each step advances by itself
// when its goal is met, judged from the model after every key or click.
type tutorial struct {
	on   bool
	step int
	base int // a count taken when the step began, for "did it change" goals
}

type tutStep struct {
	text  string
	begin func(m *Model) int // optional: the baseline for done
	done  func(m *Model, base int) bool
}

func patternNotes(m *Model, name string) int {
	if p := m.proj.Patterns[name]; p != nil {
		return len(p.Notes)
	}
	return -1
}

func effectCount(m *Model) int {
	n := len(m.proj.MasterEffects)
	for _, t := range m.proj.Tracks {
		n += len(t.Effects)
	}
	return n
}

func presetSum(m *Model) int {
	n := 0
	for _, t := range m.proj.Tracks {
		n += len(t.Preset)*7 + len(t.Inst)
	}
	return n
}

var tutSteps = []tutStep{
	{text: "Press space to play the starter song.",
		done: func(m *Model, _ int) bool { return m.playing }},
	{text: "That's the loop. Press space again to stop.",
		done: func(m *Model, _ int) bool { return !m.playing }},
	{text: "Press k (or j) to pick the Drums track, then enter to open its clip in the drum grid.",
		done: func(m *Model, _ int) bool { return m.edKind == edDrums && m.focus == focusEditor }},
	{text: "Move with h j k l and press enter to switch a few steps on or off. You hear each hit.",
		begin: func(m *Model) int { return patternNotes(m, m.drum.pattern) },
		done:  func(m *Model, b int) bool { return m.edKind == edDrums && patternNotes(m, m.drum.pattern) != b }},
	{text: "Press tab to go back to the tracks.",
		done: func(m *Model, _ int) bool { return m.focus == focusArrange }},
	{text: "Press j until Bass is selected, then enter to open its piano roll.",
		done: func(m *Model, _ int) bool { return m.edKind == edRoll && m.focus == focusEditor }},
	{text: "Press i for musical typing: your keyboard is a piano (a s d f g h j k = C D E F G A B C).",
		done: func(m *Model, _ int) bool { return m.typing }},
	{text: "Type a few notes; they're written at the cursor (or at the playhead while playing). esc stops typing.",
		done: func(m *Model, _ int) bool { return !m.typing }},
	{text: "Press tab, then I to open the instrument panel for the selected track.",
		done: func(m *Model, _ int) bool { return m.edKind == edInst && m.focus == focusEditor }},
	{text: "h/l turns the selected knob, j/k picks another. Press p for presets, choose one, enter loads it.",
		begin: presetSum,
		done:  func(m *Model, b int) bool { return presetSum(m) != b }},
	{text: "Press tab, then M for the mixer. Go down to \"+ add effect\" and press enter.",
		done: func(m *Model, _ int) bool { return m.edKind == edMixer && m.mix.mode == mixPick }},
	{text: "Pick Reverb (or Delay) and press enter. h/l adjusts its knobs, esc goes back.",
		begin: effectCount,
		done:  func(m *Model, b int) bool { return effectCount(m) > b }},
	{text: "Press tab, then N to add a track. Try Wavetable: it's the big synth.",
		begin: func(m *Model) int { return len(m.proj.Tracks) },
		done:  func(m *Model, b int) bool { return len(m.proj.Tracks) > b }},
	{text: "Save: type :w my-song and press enter.",
		done: func(m *Model, _ int) bool { return !m.dirty }},
}

func (m *Model) startTutorial() {
	m.tut = tutorial{on: true}
	m.tutBegin()
	m.status = "Tutorial started. :tutorial off stops it."
}

func (m *Model) tutBegin() {
	if s := tutSteps[m.tut.step]; s.begin != nil {
		m.tut.base = s.begin(m)
	}
}

// tutCheck advances the tutorial past every goal already met.
func (m *Model) tutCheck() {
	for m.tut.on && tutSteps[m.tut.step].done(m, m.tut.base) {
		m.tut.step++
		if m.tut.step == len(tutSteps) {
			m.tut.on = false
			m.status = "Tutorial done. ctrl+p lists every action, ? every key. Have fun."
			return
		}
		m.tutBegin()
	}
}

func (m *Model) tutorialCommand(f []string) {
	if len(f) > 1 && f[1] == "off" {
		m.tut.on = false
		m.status = "Tutorial off. :tutorial starts it again."
		return
	}
	m.startTutorial()
}

// tutLine is the status line while the tutorial runs.
func (m Model) tutLine() string {
	return sAccent.Render(fmt.Sprintf("Tutorial %d/%d ▸ ", m.tut.step+1, len(tutSteps))) + sTitle.Render(tutSteps[m.tut.step].text)
}
