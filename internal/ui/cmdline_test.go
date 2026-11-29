package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/1xxalexx1/shed/internal/seq"

	"github.com/1xxalexx1/shed/internal/project"
	"github.com/1xxalexx1/shed/internal/wav"
)

func typeCmd(m Model, line string) (Model, tea.Cmd) {
	m = press(m, ":")
	for _, r := range line {
		if r == ' ' {
			nm, _ := m.Update(tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}})
			m = nm.(Model)
			continue
		}
		m = press(m, string(r))
	}
	nm, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	return nm.(Model), cmd
}

func isQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func TestBPMKeepsMusicalPosition(t *testing.T) {
	m := testModel(t, 140, 40)
	l, r := make([]float32, 512), make([]float32, 512)
	if m.eng.Send(nil) {
		t.Fatal("engine accepted a nil command")
	}
	m = press(m, " ")
	for i := 0; i < 100; i++ { // advance a bit
		m.eng.Process(l, r)
	}
	tickBefore := m.song.Timing.FrameToTick(m.eng.Position())
	m, _ = typeCmd(m, "bpm 50")
	m.eng.Process(l[:1], r[:1])
	if m.proj.BPM != 50 || m.song.Timing.BPM != 50 || m.timing.BPM != 50 {
		t.Fatalf("bpm not applied: proj %v engine %v ui %v", m.proj.BPM, m.song.Timing.BPM, m.timing.BPM)
	}
	if d := m.song.Timing.FrameToTick(m.eng.Position()) - tickBefore; d < 0 || d > 2 {
		t.Fatalf("musical position jumped by %d ticks", d)
	}
	if m2, _ := typeCmd(m, "bpm 9000"); m2.proj.BPM != 50 {
		t.Fatal("accepted out-of-range bpm")
	}
}

func TestQuitGuards(t *testing.T) {
	m := press(testModel(t, 140, 40), "m") // now dirty
	m, cmd := typeCmd(m, "q")
	if isQuit(cmd) {
		t.Fatal(":q quit with unsaved changes")
	}
	if _, cmd = typeCmd(m, "q!"); !isQuit(cmd) {
		t.Fatal(":q! did not quit")
	}
	nm, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if isQuit(cmd) {
		t.Fatal("single q quit while dirty")
	}
	if _, cmd = nm.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}}); !isQuit(cmd) {
		t.Fatal("second q did not quit")
	}
	if _, cmd = typeCmd(m, "wq"); !isQuit(cmd) {
		t.Fatal(":wq did not quit")
	}
	if _, err := os.Stat(filepath.Join(m.dir, "project.toml")); err != nil {
		t.Fatal(":wq did not save")
	}
}

func TestLoopCommand(t *testing.T) {
	m, _ := typeCmd(testModel(t, 140, 40), "loop 2 4")
	bar := int64(seq.PPQ * 4)
	if m.proj.Loop.Start != bar || m.proj.Loop.End != 3*bar || !m.proj.Loop.Enabled {
		t.Fatalf("loop = %+v", m.proj.Loop)
	}
}

func TestExportCommand(t *testing.T) {
	m := testModel(t, 140, 40)
	out := filepath.Join(t.TempDir(), "out.wav")
	m, cmd := typeCmd(m, "export "+out)
	if cmd == nil || !m.exporting {
		t.Fatalf("export did not start: %s", m.status)
	}
	done := cmd().(exportDoneMsg)
	if done.err != nil {
		t.Fatal(done.err)
	}
	if st, err := os.Stat(out); err != nil || st.Size() < 1e6 {
		t.Fatalf("export file: %v %v", st, err)
	}
	nm, _ := m.Update(done)
	if nm.(Model).exporting {
		t.Fatal("exporting flag stuck")
	}
}

func TestSaveAs(t *testing.T) {
	m := testModel(t, 140, 40).Unsaved()
	target := filepath.Join(t.TempDir(), "tune")
	m, _ = typeCmd(m, "w "+target)
	if m.dirty || m.dir != target+".shed" || m.proj.Name != "tune" {
		t.Fatalf("save as: dirty %v dir %q name %q (%s)", m.dirty, m.dir, m.proj.Name, m.status)
	}
	if _, err := os.Stat(filepath.Join(target+".shed", "project.toml")); err != nil {
		t.Fatal(err)
	}
	other := testModel(t, 140, 40)
	other, _ = typeCmd(other, "w "+target)
	if other.dir == target+".shed" {
		t.Fatal("save as overwrote an existing project")
	}
}

func TestBurstTypingSplitsIntoKeys(t *testing.T) {
	m := testModel(t, 140, 40)
	nm, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(":bpm 90")})
	nm, _ = nm.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if got := nm.(Model).proj.BPM; got != 90 {
		t.Fatalf("burst-typed :bpm 90 gave %v", got)
	}
}

func TestExportStemsCommand(t *testing.T) {
	m := testModel(t, 140, 40)
	out := filepath.Join(t.TempDir(), "st")
	m, cmd := typeCmd(m, "export stems "+out)
	if cmd == nil {
		t.Fatalf("no export started: %s", m.status)
	}
	done := cmd().(exportDoneMsg)
	if done.err != nil || done.stems != 3 {
		t.Fatalf("stems %d err %v", done.stems, done.err)
	}
	if _, err := os.Stat(filepath.Join(out, "03-keys.wav")); err != nil {
		t.Fatal(err)
	}
}

func TestSongSettingCommands(t *testing.T) {
	m := testModel(t, 120, 36)
	m, _ = typeCmd(m, "sig 3")
	m, _ = typeCmd(m, "key D dor")
	m, _ = typeCmd(m, "name Night drive")
	if m.proj.TimeSig[0] != 3 || m.proj.Key != "D dor" || m.proj.Name != "Night drive" {
		t.Fatalf("%v %q %q", m.proj.TimeSig, m.proj.Key, m.proj.Name)
	}
	m.eng.Process(make([]float32, 64), make([]float32, 64))
	if m.song.Beats != 3 {
		t.Fatalf("engine beats %d", m.song.Beats)
	}
	m, _ = typeCmd(m, "sig 0")
	if m.proj.TimeSig[0] != 3 {
		t.Fatal("accepted 0 beats")
	}
}

func TestMIDIExportImport(t *testing.T) {
	m := testModel(t, 120, 36)
	path := filepath.Join(t.TempDir(), "song.mid")
	m.acur = 3840
	m, _ = typeCmd(m, "mark verse")
	m, _ = typeCmd(m, "export midi "+path)
	m.proj.Markers = nil
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("%v (%s)", err, m.status)
	}
	m, _ = typeCmd(m, "import "+path)
	if len(m.proj.Tracks) != 6 || len(m.song.Tracks) != 6 {
		t.Fatalf("tracks %d (%s)", len(m.proj.Tracks), m.status)
	}
	if len(m.proj.Markers) != 1 || m.proj.Markers[0].Name != "verse" {
		t.Fatalf("markers %+v", m.proj.Markers)
	}
	if m.proj.Tracks[3].Inst != "kit" || m.proj.Tracks[4].Inst != "pluck" {
		t.Fatalf("kinds %s %s", m.proj.Tracks[3].Inst, m.proj.Tracks[4].Inst)
	}
	// The imported drums play what the originals played.
	a, b := m.proj.CompileTrack(0), m.proj.CompileTrack(3)
	if len(a) != len(b) {
		t.Fatalf("drum events %d vs %d", len(a), len(b))
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("event %d: %+v vs %+v", i, a[i], b[i])
		}
	}
	if err := m.proj.Save(m.dir); err != nil {
		t.Fatal(err)
	}
	m, _ = typeCmd(m, "import /nope.mid")
	if !strings.Contains(m.status, "Couldn't import") {
		t.Fatal(m.status)
	}
}

func TestExportLoop(t *testing.T) {
	m := testModel(t, 140, 40)
	m.proj.Loop = project.Loop{Enabled: true, Start: m.bar(), End: 3 * m.bar()}
	out := filepath.Join(t.TempDir(), "loop.wav")
	m, cmd := typeCmd(m, "export loop "+out)
	if cmd == nil {
		t.Fatal(m.status)
	}
	done := cmd().(exportDoneMsg)
	if done.err != nil {
		t.Fatal(done.err)
	}
	nm, _ := m.Update(done)
	m = nm.(Model)
	a, err := wav.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	want := int(m.timing.TickToFrame(3*m.bar()) - m.timing.TickToFrame(m.bar()))
	// The export renders at 48 kHz whatever the device rate.
	want = int(float64(want) * 48000 / m.timing.SampleRate)
	if d := a.Frames() - want; d < -1 || d > 1 {
		t.Fatalf("loop export %d frames, want %d", a.Frames(), want)
	}
	m.proj.Loop = project.Loop{}
	m, _ = typeCmd(m, "export loop")
	if !strings.Contains(m.status, "No loop region") {
		t.Fatal(m.status)
	}
}
