package project

import (
	"fmt"
	"strings"

	"github.com/1xxalexx1/shed/internal/seq"
	"github.com/1xxalexx1/shed/internal/smf"
)

const drumChannel = 9 // MIDI channel 10

// MIDI renders the arrangement (every clip, looped and trimmed as it plays)
// as a MIDI file, one MIDI track per shed track. Audio tracks are skipped.
func (p *Project) MIDI() *smf.File {
	f := &smf.File{PPQ: seq.PPQ, BPM: p.BPM, Beats: p.TimeSig[0]}
	for _, mk := range p.Markers {
		f.Markers = append(f.Markers, smf.Marker{Tick: mk.Tick, Name: mk.Name})
	}
	melodic := 0
	for i, t := range p.Tracks {
		if t.Type == "audio" {
			continue
		}
		ch := drumChannel
		if t.Type != "drums" {
			ch = melodic % 16
			if ch == drumChannel {
				melodic++
				ch = melodic % 16
			}
			melodic++
		}
		tr := smf.Track{Name: t.Name}
		on := map[uint8]seq.Event{}
		for _, e := range p.CompileTrack(i) {
			switch e.Kind {
			case seq.NoteOn:
				on[e.Pitch] = e
			case seq.NoteOff:
				if s, ok := on[e.Pitch]; ok {
					tr.Notes = append(tr.Notes, smf.Note{Tick: s.Tick, Len: e.Tick - s.Tick, Pitch: int(e.Pitch), Vel: int(s.Vel), Channel: ch})
					delete(on, e.Pitch)
				}
			}
		}
		f.Tracks = append(f.Tracks, tr)
	}
	return f
}

// ImportMIDI adds one track per MIDI track that has notes: channel 10
// becomes a drum kit, everything else a pluck synth. Each gets one pattern
// and one clip at the start of the song. It returns the tracks added.
func (p *Project) ImportMIDI(f *smf.File, base string) ([]string, error) {
	bar := int64(seq.PPQ * p.TimeSig[0])
	var added []string
	for _, mt := range f.Tracks {
		if len(mt.Notes) == 0 {
			continue
		}
		drums := true
		for _, n := range mt.Notes {
			drums = drums && n.Channel == drumChannel
		}
		kind := "pluck"
		if drums {
			kind = "drums"
		}
		name := strings.TrimSpace(mt.Name)
		if name == "" {
			name = base
		}
		t, err := NewTrack(kind, trunc(name, 24))
		if err != nil {
			return added, err
		}
		pat := &seq.Pattern{Name: p.freePatternName(name)}
		var end int64
		for _, n := range mt.Notes {
			tick := n.Tick * seq.PPQ / int64(f.PPQ)
			ln := max(1, n.Len*seq.PPQ/int64(f.PPQ))
			pat.Notes = append(pat.Notes, seq.Note{Tick: tick, Len: ln, Pitch: n.Pitch, Vel: max(1, min(127, n.Vel))})
			end = max(end, tick+ln)
		}
		pat.Len = max(bar, (end+bar-1)/bar*bar)
		for i := range pat.Notes { // a note can't start at or past the end
			pat.Notes[i].Len = min(pat.Notes[i].Len, pat.Len-pat.Notes[i].Tick)
		}
		if p.Patterns == nil {
			p.Patterns = map[string]*seq.Pattern{}
		}
		p.Patterns[pat.Name] = pat
		t.Clips = []Clip{{Start: 0, Length: pat.Len, Pattern: pat.Name}}
		p.Tracks = append(p.Tracks, t)
		added = append(added, t.Name)
	}
	if len(added) == 0 {
		return nil, fmt.Errorf("the MIDI file has no notes")
	}
	for _, mk := range f.Markers { // keep the file's markers where shed has none
		tick := mk.Tick * seq.PPQ / int64(f.PPQ)
		if _, taken := p.markerAt(tick); !taken {
			p.SetMarker(tick, trunc(strings.TrimSpace(mk.Name), maxMarkerName))
		}
	}
	return added, nil
}

func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// freePatternName turns s into an unused pattern name.
func (p *Project) freePatternName(s string) string {
	var b []rune
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
			b = append(b, r)
		case r == ' ':
			b = append(b, '-')
		}
	}
	if len(b) == 0 {
		b = []rune("midi")
	}
	if len(b) > 56 {
		b = b[:56]
	}
	for i := 1; ; i++ {
		n := fmt.Sprintf("%s%d", string(b), i)
		if _, ok := p.Patterns[n]; !ok {
			return n
		}
	}
}
