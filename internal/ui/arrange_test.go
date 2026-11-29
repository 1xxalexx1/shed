package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"

	"github.com/1xxalexx1/shed/internal/seq"
)

func clips(m Model, ti int) []string {
	var out []string
	for _, c := range m.proj.Tracks[ti].Clips {
		out = append(out, c.Pattern)
	}
	return out
}

func TestArrangeClipOps(t *testing.T) {
	m := testModel(t, 140, 40)
	bar := int64(seq.PPQ * 4)
	// Bass track (index 1) has one 8-bar clip at 0.
	m = press(m, "j")
	m = press(m, "d")
	if len(m.proj.Tracks[1].Clips) != 2 || m.proj.Tracks[1].Clips[1].Start != 8*bar || m.acur != 8*bar {
		t.Fatalf("duplicate: %+v acur %d", m.proj.Tracks[1].Clips, m.acur)
	}
	// Duplicating at the same spot again would overlap the next clip? No: the copy's end is free.
	m = press(m, "x")
	if len(m.proj.Tracks[1].Clips) != 1 {
		t.Fatal("delete failed")
	}
	// Split the original at bar 3, where no note crosses the cut.
	m.acur = 2 * bar
	m = press(m, "t")
	cl := m.proj.Tracks[1].Clips
	if len(cl) != 2 || cl[0].Length != 2*bar || cl[1].Start != 2*bar || cl[1].Offset != 2*bar {
		t.Fatalf("split: %+v", cl)
	}
	// Splitting where no note crosses must not change what plays.
	whole := testModel(t, 140, 40)
	a, b := whole.proj.CompileTrack(1), m.proj.CompileTrack(1)
	if len(a) != len(b) {
		t.Fatalf("split changed events: %d vs %d", len(a), len(b))
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("split changed event %d: %+v vs %+v", i, a[i], b[i])
		}
	}
	// Moving the right half left would overlap: refused.
	m = press(m, "<")
	if m.proj.Tracks[1].Clips[1].Start != 2*bar {
		t.Fatal("move into overlap allowed")
	}
	m = press(m, ">", ",")
	cl = m.proj.Tracks[1].Clips
	if cl[1].Start != 2*bar+seq.PPQ || cl[1].Length != 6*bar-seq.PPQ {
		t.Fatalf("move/resize: %+v", cl[1])
	}
	m = press(m, "u")
	if p := m.proj.Tracks[1].Clips[1].Pattern; p == "bass1" || m.proj.Patterns[p] == nil {
		t.Fatalf("make unique gave %q", p)
	}
	if !m.dirty {
		t.Fatal("not dirty")
	}
}

func TestArrangeNewClipAndLoop(t *testing.T) {
	m := testModel(t, 140, 40)
	bar := int64(seq.PPQ * 4)
	m = press(m, "n") // drums track, cursor inside existing clip: goes after it
	cl := m.proj.Tracks[0].Clips
	if len(cl) != 2 || cl[1].Start != cl[0].Start+cl[0].Length {
		t.Fatalf("new clip overlapped or misplaced: %+v", cl)
	}
	m.acur = 20 * bar
	m = press(m, "n")
	cl = m.proj.Tracks[0].Clips
	if len(cl) != 3 || cl[2].Start != 20*bar || m.proj.Patterns[cl[2].Pattern].Len != bar {
		t.Fatalf("new drum clip: %+v", cl)
	}
	m.acur = bar
	m = press(m, "[")
	m.acur = 3 * bar
	m = press(m, "]")
	if m.proj.Loop.Start != bar || m.proj.Loop.End != 3*bar+seq.PPQ {
		t.Fatalf("loop %+v", m.proj.Loop)
	}
}

func TestTrackCommands(t *testing.T) {
	m := testModel(t, 140, 40)
	m, _ = typeCmd(m, "track add synth Lead Line")
	if len(m.proj.Tracks) != 4 || m.proj.Tracks[3].Name != "Lead Line" || len(m.song.Tracks) != 4 || m.sel != 3 {
		t.Fatalf("add: %d tracks, sel %d", len(m.proj.Tracks), m.sel)
	}
	m = press(m, "n")
	l, r := make([]float32, 64), make([]float32, 64)
	m.eng.Process(l, r)
	if m.eng.Song() != m.song {
		t.Fatal("engine did not get the new song")
	}
	m, _ = typeCmd(m, "track rename Lead")
	if m.proj.Tracks[3].Name != "Lead" {
		t.Fatal("rename failed")
	}
	m.sel = 0
	m, _ = typeCmd(m, "track rm")
	if len(m.proj.Tracks) != 3 || m.proj.Tracks[0].Name != "Bass" || len(m.song.Tracks) != 3 || len(m.meters) != 3 {
		t.Fatalf("rm: %+v", clips(m, 0))
	}
	m, _ = typeCmd(m, "track add tuba")
	if len(m.proj.Tracks) != 3 {
		t.Fatal("accepted bad track type")
	}
	if err := m.proj.Save(m.dir); err != nil {
		t.Fatalf("save after edits: %v", err)
	}
}

func TestManyTracksKeepSelectionVisible(t *testing.T) {
	m := testModel(t, 100, 30)
	for i := 0; i < 10; i++ {
		m, _ = typeCmd(m, "track add synth Extra")
	}
	m, _ = typeCmd(m, "track rename Last")
	m = press(m, "enter", "tab") // editor open, focus back on tracks
	if m.edKind == edNone {
		t.Fatal("editor not open")
	}
	if v := m.View(); !strings.Contains(v, "Last") {
		t.Fatal("selected track scrolled out of view")
	}
	if n := len(strings.Split(m.View(), "\n")); n != 30 {
		t.Fatalf("%d lines", n)
	}
}

func TestNewTrackPicker(t *testing.T) {
	m := press(testModel(t, 140, 40), "N")
	if m.edKind != edTrackPick {
		t.Fatal("N did not open the track picker")
	}
	for _, l := range strings.Split(m.View(), "\n") {
		if w := lipgloss.Width(l); w != 140 {
			t.Fatalf("picker line width %d", w)
		}
	}
	m = press(m, "j", "j", "enter") // FM
	drain(m)
	last := len(m.proj.Tracks) - 1
	if len(m.proj.Tracks) != 4 || m.proj.Tracks[last].Inst != "fm" || m.sel != last {
		t.Fatalf("picker added %+v", m.proj.Tracks[last])
	}
	if m.edKind != edNone || m.focus != focusArrange {
		t.Fatal("picker did not close")
	}
	m = press(m, "N", "esc")
	if len(m.proj.Tracks) != 4 || m.edKind != edNone {
		t.Fatal("esc did not cancel")
	}
	// New track is empty: n makes a clip right at the cursor.
	m = press(m, "n")
	if len(m.proj.Tracks[last].Clips) != 1 || m.proj.Tracks[last].Clips[0].Start != 0 {
		t.Fatalf("clips %+v", m.proj.Tracks[last].Clips)
	}
}

func TestNewClipFallsBackAfterLastClip(t *testing.T) {
	m := press(testModel(t, 140, 40), "j") // Bass: one 8-bar clip at bar 1, cursor at bar 1
	m = press(m, "n")
	cl := m.proj.Tracks[1].Clips
	if len(cl) != 2 || cl[1].Start != 8*seq.PPQ*4 || m.acur != cl[1].Start {
		t.Fatalf("clips %+v acur %d (%s)", cl, m.acur, m.status)
	}
	if !strings.Contains(m.status, "bar 9") {
		t.Fatalf("status %q", m.status)
	}
}

func TestClipCopyPaste(t *testing.T) {
	m := press(testModel(t, 140, 40), "j") // Bass, cursor on its clip
	m = press(m, "y")
	m.acur = 12 * seq.PPQ * 4
	m = press(m, "p")
	cl := m.proj.Tracks[1].Clips
	if len(cl) != 2 || cl[1].Start != 12*seq.PPQ*4 || cl[1].Pattern != cl[0].Pattern {
		t.Fatalf("paste: %+v", cl)
	}
	m = press(m, "k", "p") // drums track: wrong kind
	if len(m.proj.Tracks[0].Clips) != 1 || !strings.Contains(m.status, "melodic") {
		t.Fatalf("pasted across kinds: %s", m.status)
	}
	// The loop region is drawn on the ruler.
	if !strings.Contains(m.View(), "─") {
		t.Fatal("no loop marker")
	}
}

func TestClipCommandPlacesPattern(t *testing.T) {
	m := testModel(t, 140, 40)
	bar := m.bar()
	m.sel, m.acur = 2, 8*bar // Bass
	before := len(m.proj.Tracks[2].Clips)
	m, _ = typeCmd(m, "clip bass1")
	tr := m.proj.Tracks[2]
	if len(tr.Clips) != before+1 {
		t.Fatalf("clips %d (%s)", len(tr.Clips), m.status)
	}
	c := tr.Clips[len(tr.Clips)-1]
	if c.Start != 8*bar || c.Pattern != "bass1" || c.Length != m.proj.Patterns["bass1"].Len {
		t.Fatalf("clip %+v", c)
	}
	m.sel, m.acur = 0, 8*bar // Drums: a melodic pattern doesn't belong there
	m, _ = typeCmd(m, "clip bass1")
	if !strings.Contains(m.status, "melodic") {
		t.Fatal(m.status)
	}
	m, _ = typeCmd(m, "clip nope")
	if !strings.Contains(m.status, "No pattern") {
		t.Fatal(m.status)
	}
	m, _ = typeCmd(m, "clip")
	if !strings.Contains(m.status, "beat1") {
		t.Fatal(m.status)
	}
}
