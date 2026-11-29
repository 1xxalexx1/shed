package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/1xxalexx1/shed/internal/fx"
)

func click(m Model, x, y int) Model {
	nm, _ := m.Update(tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	return nm.(Model)
}

func TestMouseArrange(t *testing.T) {
	m := testModel(t, 120, 36)
	tl := 1 + listW + 1   // first timeline column on screen
	m = click(m, tl+4, 4) // Bass row, cell 4
	if m.sel != 1 || m.acur != 4*m.zoom || m.focus != focusArrange {
		t.Fatalf("sel %d acur %d", m.sel, m.acur)
	}
	// M on the Bass row ("2 Bass     " then " M").
	m = click(m, 1+12, 4)
	if !m.proj.Tracks[1].Mute {
		t.Fatal("click on M did not mute")
	}
	nm, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlZ})
	if nm.(Model).proj.Tracks[1].Mute {
		t.Fatal("mouse mute not undoable")
	}
	// Ruler click moves the playhead.
	m = click(m, tl+8, 2)
	if m.pos != m.timing.TickToFrame(8*m.zoom) {
		t.Fatalf("pos %d", m.pos)
	}
	// Double click on a clip opens it.
	m = click(click(m, tl+2, 3), tl+2, 3)
	if m.edKind != edDrums {
		t.Fatalf("double click opened %v", m.edKind)
	}
}

func TestMouseDrumsAndRoll(t *testing.T) {
	m := testModel(t, 120, 36)
	m = press(m, "enter") // drums
	l := m.layout()
	p := m.proj.Patterns[m.drum.pattern]
	before := len(p.Notes)
	had := stepNote(p, 0, 1) >= 0
	m = click(m, 1+drumLabelW+stepW, l.edY+2) // kick, step 2
	if m.drum.step != 1 || m.drum.row != 0 || (stepNote(m.proj.Patterns[m.drum.pattern], 0, 1) >= 0) == had {
		t.Fatalf("step click: step %d row %d notes %d→%d", m.drum.step, m.drum.row, before, len(m.proj.Patterns[m.drum.pattern].Notes))
	}
	m = press(m, "tab", "j", "enter") // bass piano roll
	l = m.layout()
	c := m
	c.editorView(m.w-2, l.edH)
	top := c.roll.top
	n := len(m.proj.Patterns[m.roll.pattern].Notes)
	m = click(m, 1+gutterW+1+3, l.edY+2+1) // one row under the top, cell 3
	if m.roll.pitch != top-1 || m.roll.cur != 3*m.roll.grid {
		t.Fatalf("roll cursor %d %d", m.roll.pitch, m.roll.cur)
	}
	if d := len(m.proj.Patterns[m.roll.pattern].Notes) - n; d != 1 && d != -1 {
		t.Fatalf("roll click changed %d notes", d)
	}
}

func TestMouseInstSlider(t *testing.T) {
	m := press(testModel(t, 120, 36), "j", "I")
	l := m.layout()
	ps := m.proj.Tracks[1].Params()
	m = click(m, 1+2+9+1+18+1, l.edY+1+5) // far left of the 6th param's bar
	ps = m.proj.Tracks[1].Params()
	if m.ip.param != 5 || ps[5].Get() > ps[5].Min+(ps[5].Max-ps[5].Min)*0.1 {
		t.Fatalf("param %d value %v (min %v)", m.ip.param, ps[5].Get(), ps[5].Min)
	}
	nm, _ := m.Update(tea.MouseMsg{X: 1 + 2 + 9 + 1 + 18 + 1 + 30, Y: l.edY + 1 + 5, Action: tea.MouseActionMotion, Button: tea.MouseButtonLeft})
	m = nm.(Model)
	if v := m.proj.Tracks[1].Params()[5].Get(); v < ps[5].Min+(ps[5].Max-ps[5].Min)*0.5 {
		t.Fatalf("drag left value at %v", v)
	}
	if len(m.hist.undo) != 1 {
		t.Fatalf("drag made %d undo steps", len(m.hist.undo))
	}
}

func TestMouseMixerAddEffect(t *testing.T) {
	m := press(testModel(t, 120, 36), "M")
	l := m.layout()
	m = click(m, 1+stripW+3, l.edY+2+mxFx0) // Bass strip, first slot: "+ add effect"
	if m.mix.mode != mixPick || m.mix.strip != 1 {
		t.Fatalf("mode %v strip %d", m.mix.mode, m.mix.strip)
	}
	idx := -1
	for i, ty := range fx.Types() {
		if ty == "reverb" {
			idx = i
		}
	}
	m = click(m, 5, l.edY+1+idx)
	if es := m.proj.Tracks[1].Effects; len(es) != 1 || es[0].Type != "reverb" || m.mix.mode != mixFx {
		t.Fatalf("effects %+v mode %v", es, m.mix.mode)
	}
	// Click the far right of the first param's bar.
	barW := max(10, min(40, m.w-2-44))
	m = click(m, 1+2+16+1+barW-1, l.edY+1)
	spec, _ := fx.Lookup("reverb")
	p := spec.Params[0]
	if v := m.proj.Tracks[1].Effects[0].Params[p.Name]; v < p.Max-(p.Max-p.Min)*0.05 {
		t.Fatalf("%s = %v", p.Name, v)
	}
	if !strings.Contains(m.View(), "esc back to strips") {
		t.Fatal("footer does not show effect keys")
	}
}

func TestPickerHeaderNamesTheRealSlot(t *testing.T) {
	m := press(testModel(t, 140, 40), "M")
	m.mix.strip = 1 // a strip with no effects in the starter song
	if fx := m.effectsOf(1); fx == nil || len(*fx) != 0 {
		t.Skip("starter strip 1 has effects")
	}
	m.mix.row = mxFx0 + 2 // the third, empty slot
	m = press(m, "enter")
	if !strings.Contains(m.View(), "slot 1") {
		t.Fatal("picker header should name slot 1, where the effect will go")
	}
}
