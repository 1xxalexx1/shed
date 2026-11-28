package project

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestNoteNames(t *testing.T) {
	for n := 0; n < 128; n++ {
		got, err := ParseNote(NoteName(n))
		if err != nil || got != n {
			t.Fatalf("%d -> %q -> %d, %v", n, NoteName(n), got, err)
		}
	}
	if n, _ := ParseNote("Eb3"); n != 51 {
		t.Fatalf("Eb3 = %d", n)
	}
	if NoteName(60) != "C4" {
		t.Fatalf("60 = %s", NoteName(60))
	}
	for _, bad := range []string{"", "H2", "C", "C99", "-1"} {
		if _, err := ParseNote(bad); err == nil {
			t.Errorf("ParseNote(%q) accepted", bad)
		}
	}
}

func TestRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "song.shed")
	p := NewStarter("song")
	if err := p.Save(dir); err != nil {
		t.Fatal(err)
	}
	q, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p.Tracks, q.Tracks) {
		t.Fatalf("tracks differ:\n%+v\n%+v", p.Tracks, q.Tracks)
	}
	for name, pat := range p.Patterns {
		if !reflect.DeepEqual(pat.Notes, q.Patterns[name].Notes) {
			t.Fatalf("pattern %s differs", name)
		}
	}
	// Saving again must be byte-identical (stable, diffable output).
	a, _ := os.ReadFile(filepath.Join(dir, "project.toml"))
	b1, _ := os.ReadFile(filepath.Join(dir, "patterns", "bass1.toml"))
	if err := q.Save(dir); err != nil {
		t.Fatal(err)
	}
	a2, _ := os.ReadFile(filepath.Join(dir, "project.toml"))
	b2, _ := os.ReadFile(filepath.Join(dir, "patterns", "bass1.toml"))
	if string(a) != string(a2) || string(b1) != string(b2) {
		t.Fatal("re-save not byte-identical")
	}
	if !strings.Contains(string(b1), `pitch = "A2"`) {
		t.Fatalf("pattern file not human-readable:\n%s", b1)
	}
}

func TestRejectsNewerFormat(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "project.toml"), []byte("format_version = 99\n"), 0o644)
	_, err := Load(dir)
	if err == nil || !strings.Contains(err.Error(), "Update shed") {
		t.Fatalf("err = %v", err)
	}
}

func TestRejectsMissingPattern(t *testing.T) {
	p := NewStarter("x")
	delete(p.Patterns, "bass1")
	if err := p.Validate(); err == nil {
		t.Fatal("missing pattern accepted")
	}
}

func TestSaveRemovesOrphanPatterns(t *testing.T) {
	dir := t.TempDir()
	p := NewStarter("x")
	p.Save(dir)
	p.Tracks = p.Tracks[:1]
	delete(p.Patterns, "chords1")
	if err := p.Save(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "patterns", "chords1.toml")); !os.IsNotExist(err) {
		t.Fatal("orphan pattern file left behind")
	}
}

func TestBuildSong(t *testing.T) {
	s, err := NewStarter("x").BuildSong(48000)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Tracks) != 2 || len(s.Tracks[0].Events) == 0 {
		t.Fatalf("song = %+v", s)
	}
}
