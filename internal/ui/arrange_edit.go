package ui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/1xxalexx1/shed/internal/dsp"
	"github.com/1xxalexx1/shed/internal/engine"
	"github.com/1xxalexx1/shed/internal/project"
	"github.com/1xxalexx1/shed/internal/seq"
)

func (m *Model) bar() int64 { return int64(seq.PPQ * m.proj.TimeSig[0]) }

// clipAt returns the index of the clip on track ti covering tick, or -1.
func (m *Model) clipAt(ti int, tick int64) int {
	if ti >= len(m.proj.Tracks) {
		return -1
	}
	for i, c := range m.proj.Tracks[ti].Clips {
		if tick >= c.Start && tick < c.Start+c.Length {
			return i
		}
	}
	return -1
}

// fits reports whether [start, start+n) is free on track ti, ignoring clip
// index except.
func (m *Model) fits(ti int, start, n int64, except int) bool {
	if start < 0 || n <= 0 {
		return false
	}
	for i, c := range m.proj.Tracks[ti].Clips {
		if i != except && start < c.Start+c.Length && c.Start < start+n {
			return false
		}
	}
	return true
}

// cursorVisible scrolls the arrange view so the cursor is on screen.
func (m *Model) cursorVisible() {
	cells := int64(m.timelineW())
	if cells <= 0 {
		return
	}
	if m.acur < m.scroll {
		m.scroll = m.acur / m.bar() * m.bar()
	} else if m.acur >= m.scroll+cells*m.zoom {
		m.scroll = (m.acur - cells*m.zoom/2) / m.bar() * m.bar()
	}
	m.scroll = max(0, m.scroll)
}

// arrangeKey handles clip and cursor keys while the arrange view has focus.
func (m *Model) arrangeKey(k string) bool {
	if len(m.proj.Tracks) == 0 {
		return false
	}
	if m.lane.on && m.laneKey(k) {
		return true
	}
	ti := m.sel
	t := &m.proj.Tracks[ti]
	ci := m.clipAt(ti, m.acur)
	changed := false
	switch k {
	case "A":
		m.openLane()
		return true
	case "left", "h":
		m.acur = max(0, m.acur-m.zoom)
	case "right", "l":
		m.acur += m.zoom
	case "(", ")":
		dir := 1
		if k == "(" {
			dir = -1
		}
		if mk, ok := m.proj.NextMarker(m.acur, dir); ok {
			m.acur = mk.Tick
			m.status = "Marker: " + mk.Name + ". g plays from here."
		} else if len(m.proj.Markers) == 0 {
			m.status = "No markers yet: :mark NAME puts one at the cursor."
		} else {
			m.status = "No more markers that way."
		}
	case "b":
		m.acur = max(0, (m.acur-1)/m.bar()*m.bar())
	case "w":
		m.acur = (m.acur/m.bar() + 1) * m.bar()
	case "J", "shift+down":
		m.moveTrack(1)
		return true
	case "K", "shift+up":
		m.moveTrack(-1)
		return true
	case "H", "L", "shift+left", "shift+right":
		// Shift every clip on the track in time.
		d := m.zoom
		if k == "H" || k == "shift+left" {
			d = -d
		}
		if len(t.Clips) == 0 {
			m.status = "Track has no clips to move."
			return true
		}
		for _, c := range t.Clips {
			if c.Start+d < 0 {
				m.status = "Track is already at the start."
				return true
			}
		}
		for i := range t.Clips {
			t.Clips[i].Start += d
		}
		m.acur = max(0, m.acur+d)
		changed = true
	case "alt+j", "alt+k", "alt+down", "alt+up", "{", "}":
		if ci < 0 {
			m.status = "No clip under the cursor."
			return true
		}
		d := 1
		if k == "alt+k" || k == "alt+up" || k == "{" {
			d = -1
		}
		m.moveClipTrack(ti, ci, d)
		return true
	case "enter":
		m.openEditor()
		return true
	case "n":
		if t.Type == "audio" {
			m.status = "Audio tracks get clips from recording (R) or :sample FILE.wav."
			return true
		}
		start := m.acur / m.bar() * m.bar()
		moved := false
		ci := m.newClipAt(ti, start)
		if ci < 0 {
			// No room at the cursor: put it after the track's last clip.
			var end int64
			for _, c := range t.Clips {
				end = max(end, c.Start+c.Length)
			}
			start = (end + m.bar() - 1) / m.bar() * m.bar()
			moved = true
			ci = m.newClipAt(ti, start)
		}
		name := t.Clips[ci].Pattern
		m.acur = start
		m.status = "New clip " + name + ". Press enter to edit it."
		if moved {
			m.status = fmt.Sprintf("No room at the cursor, so new clip %s went to bar %d. Press enter to edit it.", name, start/m.bar()+1)
		}
		changed = true
	case "d":
		if ci < 0 {
			m.status = "No clip under the cursor."
			return true
		}
		c := t.Clips[ci]
		if !m.fits(ti, c.Start+c.Length, c.Length, -1) {
			m.status = "No room to duplicate: something is in the way."
			return true
		}
		c.Start += c.Length
		t.Clips = append(t.Clips, c)
		m.acur = c.Start
		changed = true
	case "y":
		if ci < 0 {
			m.status = "No clip under the cursor to copy."
			return true
		}
		c := t.Clips[ci]
		m.clipBoard, m.clipKind = &c, kindOf(t)
		m.status = "Copied the clip. p pastes it at the cursor (it stays linked: edits change both; u makes it unique)."
		return true
	case "p":
		if m.clipBoard == nil {
			m.status = "Nothing copied: y copies the clip under the cursor."
			return true
		}
		if kindOf(t) != m.clipKind {
			m.status = fmt.Sprintf("That clip came from a %s track; paste it on one of those.", m.clipKind)
			return true
		}
		c := *m.clipBoard
		c.Start = m.acur
		if !m.fits(ti, c.Start, c.Length, -1) {
			m.status = "No room to paste here: something is in the way."
			return true
		}
		t.Clips = append(t.Clips, c)
		m.acur = c.Start + c.Length
		m.status = "Pasted."
		changed = true
	case "x", "delete", "backspace":
		if ci < 0 {
			return true
		}
		t.Clips = append(t.Clips[:ci], t.Clips[ci+1:]...)
		changed = true
	case "t":
		if ci < 0 {
			m.status = "No clip under the cursor."
			return true
		}
		c := t.Clips[ci]
		at := m.acur / m.zoom * m.zoom
		if at <= c.Start || at >= c.Start+c.Length {
			m.status = "Move the cursor inside the clip to split it."
			return true
		}
		left, right := c, c
		left.Length = at - c.Start
		right.Start, right.Length, right.Offset = at, c.Start+c.Length-at, c.Offset+at-c.Start
		t.Clips[ci] = left
		t.Clips = append(t.Clips, right)
		changed = true
	case ",", ".":
		if ci < 0 {
			return true
		}
		c := &t.Clips[ci]
		n := c.Length + m.zoom
		if k == "," {
			n = c.Length - m.zoom
		}
		if n < m.zoom || !m.fits(ti, c.Start, n, ci) {
			return true
		}
		c.Length = n
		if m.acur >= c.Start+c.Length {
			m.acur = c.Start + c.Length - m.zoom
		}
		changed = true
	case "<", ">", "alt+h", "alt+l", "alt+left", "alt+right":
		if ci < 0 {
			return true
		}
		c := &t.Clips[ci]
		d := m.zoom
		if k == "<" || k == "alt+h" || k == "alt+left" {
			d = -d
		}
		if !m.fits(ti, c.Start+d, c.Length, ci) {
			return true
		}
		c.Start += d
		m.acur += d
		changed = true
	case "u":
		if ci < 0 {
			return true
		}
		if t.Clips[ci].Audio != "" {
			m.status = "Audio clips don't share patterns: nothing to make unique."
			return true
		}
		old := m.proj.Patterns[t.Clips[ci].Pattern]
		name := m.uniquePattern(strings.TrimRight(old.Name, "0123456789"))
		cp := *old
		cp.Name, cp.Notes = name, append([]seq.Note(nil), old.Notes...)
		m.proj.Patterns[name] = &cp
		t.Clips[ci].Pattern = name
		m.status = "Clip now uses its own pattern, " + name + "."
		changed = true
	case "[", "]":
		at := m.acur / m.zoom * m.zoom
		lp := m.proj.Loop
		if k == "[" {
			lp.Start = at
		} else {
			lp.End = at + m.zoom
		}
		if lp.End <= lp.Start {
			m.status = "Loop end must be after loop start."
			return true
		}
		lp.Enabled = true
		m.proj.Loop = lp
		song := m.song
		m.send(func(*engine.Engine) { song.Loop, song.LoopStart, song.LoopEnd = true, lp.Start, lp.End })
		m.dirty = true
		pa, pb := seq.TickToPos(lp.Start, m.proj.TimeSig[0]), seq.TickToPos(lp.End, m.proj.TimeSig[0])
		m.status = fmt.Sprintf("Loop %s to %s.", pa, pb)
		return true
	default:
		return false
	}
	m.cursorVisible()
	if changed {
		m.dirty = true
		m.trackChanged(ti)
	}
	return true
}

// moveTrack moves the selected track d places (up is -1). The engine track
// moves with it, so its instrument and effect tails carry on.
func (m *Model) moveTrack(d int) {
	i, j := m.sel, m.sel+d
	if j < 0 || j >= len(m.proj.Tracks) {
		m.status = "Track is already at the edge."
		return
	}
	ts := m.proj.Tracks
	ts[i], ts[j] = ts[j], ts[i]
	tracks := append([]*engine.Track(nil), m.song.Tracks...)
	tracks[i], tracks[j] = tracks[j], tracks[i]
	if i < len(m.meters) && j < len(m.meters) {
		m.meters[i], m.meters[j] = m.meters[j], m.meters[i]
	}
	m.rebuildSong(tracks)
	swap := func(x *int) {
		switch *x {
		case i:
			*x = j
		case j:
			*x = i
		}
	}
	swap(&m.roll.track)
	swap(&m.drum.track)
	swap(&m.ip.track)
	if m.mix.strip < len(ts) {
		swap(&m.mix.strip)
	}
	m.sel = j
	m.status = fmt.Sprintf("Moved %s to position %d.", ts[j].Name, j+1)
}

// moveClipTrack moves clip ci of track ti to the nearest track in direction
// d that plays the same kind of notes, keeping its position in time.
func (m *Model) moveClipTrack(ti, ci, d int) {
	src := &m.proj.Tracks[ti]
	j := ti + d
	for j >= 0 && j < len(m.proj.Tracks) && kindOf(&m.proj.Tracks[j]) != kindOf(src) {
		j += d
	}
	if j < 0 || j >= len(m.proj.Tracks) {
		kind, dir := kindOf(src), "below"
		if kind == "drums" {
			kind = "drum"
		}
		if d < 0 {
			dir = "above"
		}
		m.status = fmt.Sprintf("No %s track %s to move the clip to.", kind, dir)
		return
	}
	c := src.Clips[ci]
	if !m.fits(j, c.Start, c.Length, -1) {
		m.status = fmt.Sprintf("%s already has a clip there.", m.proj.Tracks[j].Name)
		return
	}
	src.Clips = append(src.Clips[:ci], src.Clips[ci+1:]...)
	m.proj.Tracks[j].Clips = append(m.proj.Tracks[j].Clips, c)
	// An open editor on this clip's pattern follows it.
	if m.roll.track == ti && m.roll.pattern == c.Pattern {
		m.roll.track = j
	}
	if m.drum.track == ti && m.drum.pattern == c.Pattern {
		m.drum.track = j
	}
	m.sel = j
	m.dirty = true
	m.trackChanged(ti)
	m.trackChanged(j)
	m.status = fmt.Sprintf("Moved clip to %s.", m.proj.Tracks[j].Name)
}

// rebuildSong hands the engine a new track list after tracks are added or
// removed. Existing engine tracks (and their instruments) are reused.
func (m *Model) rebuildSong(tracks []*engine.Track) {
	s := &engine.Song{
		Timing:    m.timing,
		Tracks:    tracks,
		Master:    dsp.DbToGain(m.proj.MasterDB),
		Loop:      m.proj.Loop.Enabled,
		LoopStart: m.proj.Loop.Start,
		LoopEnd:   m.proj.Loop.End,
	}
	// Build the master chain from the project rather than reading the live
	// one, which belongs to the audio thread.
	if effs, err := project.BuildEffects(m.proj.MasterEffects, m.timing.SampleRate, m.proj.BPM); err == nil {
		s.MasterInserts = effs
		m.fxKinds[masterKey] = kindsOf(m.proj.MasterEffects)
	}
	m.song = s
	m.send(func(e *engine.Engine) { e.SetSong(s) })
	meters := make([]float32, len(tracks))
	copy(meters, m.meters)
	m.meters = meters
	m.dirty = true
}

func (m *Model) trackCommand(args []string) {
	if len(args) == 0 {
		m.status = "Usage: :track add pluck|pad|fm|wave|drums|sampler|audio [name], :track rm, :track rename NAME"
		return
	}
	switch args[0] {
	case "add":
		if len(args) < 2 {
			m.status = "Usage: :track add pluck|pad|fm|wave|drums|sampler|audio [name]"
			return
		}
		name := strings.Join(args[2:], " ")
		if name == "" {
			name = map[string]string{"synth": "Synth", "pluck": "Pluck", "pad": "Pad", "fm": "FM", "wave": "Wave", "drums": "Drums", "kit": "Drums", "sampler": "Sampler", "audio": "Audio"}[args[1]]
			if name == "" {
				name = "Track"
			}
		}
		t, err := project.NewTrack(args[1], name)
		if err != nil {
			m.status = err.Error()
			return
		}
		in, err := m.proj.NewInstrument(&t, m.timing.SampleRate)
		if err != nil {
			m.status = err.Error()
			return
		}
		m.proj.Tracks = append(m.proj.Tracks, t)
		tracks := append(append([]*engine.Track(nil), m.song.Tracks...), engine.NewTrack(in, nil))
		m.rebuildSong(tracks)
		m.sel = len(m.proj.Tracks) - 1
		m.status = fmt.Sprintf("Added %s track %q. Press n to make a clip.", args[1], name)
		if t.Type == "sampler" {
			m.status = fmt.Sprintf("Added sampler %q. Load a WAV with :sample path/to/file.wav", name)
		}
		if t.Type == "audio" {
			m.status = fmt.Sprintf("Added audio track %q. R records from your input; :sample FILE.wav places a WAV.", name)
		}
	case "rm":
		if len(m.proj.Tracks) <= 1 {
			m.status = "A song needs at least one track."
			return
		}
		i := m.sel
		name := m.proj.Tracks[i].Name
		m.proj.Tracks = append(m.proj.Tracks[:i:i], m.proj.Tracks[i+1:]...)
		tracks := append(append([]*engine.Track(nil), m.song.Tracks[:i]...), m.song.Tracks[i+1:]...)
		meters := append(append([]float32(nil), m.meters[:i]...), m.meters[i+1:]...)
		m.meters = meters
		m.rebuildSong(tracks)
		switch et := m.edTrack(); {
		case m.edKind != edNone && et == i:
			m.edKind, m.focus = edNone, focusArrange
		case et > i:
			m.roll.track--
			m.drum.track--
		}
		m.sel = min(m.sel, len(m.proj.Tracks)-1)
		m.status = fmt.Sprintf("Removed track %q.", name)
	case "rename":
		name := strings.TrimSpace(strings.Join(args[1:], " "))
		if name == "" {
			m.status = "Usage: :track rename NAME"
			return
		}
		m.proj.Tracks[m.sel].Name = name
		m.dirty = true
	default:
		m.status = "Unknown :track command. Use add, rm, or rename."
	}
}

// markCommand is :mark NAME (at the arrange cursor) and :mark rm.
func (m *Model) markCommand(f []string) {
	at := m.acur
	if len(f) < 2 {
		m.status = "Usage: :mark NAME puts a marker at the cursor, :mark rm removes it. ( and ) jump between markers."
		return
	}
	if f[1] == "rm" && len(f) == 2 {
		if m.proj.DeleteMarker(at) {
			m.dirty = true
			m.status = "Marker removed."
		} else {
			m.status = "No marker at the cursor: ( and ) jump to one."
		}
		return
	}
	name := strings.Join(f[1:], " ")
	if err := m.proj.SetMarker(at, name); err != nil {
		m.status = err.Error()
		return
	}
	m.dirty = true
	m.status = fmt.Sprintf("Marker %q at %s.", name, seq.TickToPos(at, m.proj.TimeSig[0]))
}

// clipCommand is :clip NAME: a linked clip of an existing pattern at the
// cursor on the selected track.
func (m *Model) clipCommand(f []string) {
	if len(f) != 2 {
		names := make([]string, 0, len(m.proj.Patterns))
		for n := range m.proj.Patterns {
			names = append(names, n)
		}
		sort.Strings(names)
		m.status = "Usage: :clip PATTERN (tab completes). Patterns: " + strings.Join(names, ", ")
		return
	}
	if m.sel >= len(m.proj.Tracks) {
		return
	}
	p := m.proj.Patterns[f[1]]
	if p == nil {
		m.status = "No pattern called " + f[1] + ". Tab completes the names."
		return
	}
	t := &m.proj.Tracks[m.sel]
	if t.Type == "audio" {
		m.status = "Audio tracks hold recordings, not patterns."
		return
	}
	for i := range m.proj.Tracks {
		o := &m.proj.Tracks[i]
		for _, c := range o.Clips {
			if c.Pattern == p.Name && kindOf(o) != kindOf(t) {
				m.status = fmt.Sprintf("%s is used on %s tracks; put it on one of those.", p.Name, kindOf(o))
				return
			}
		}
	}
	start := m.acur / m.bar() * m.bar()
	if !m.fits(m.sel, start, p.Len, -1) {
		m.status = "No room for it at the cursor: something is in the way."
		return
	}
	t.Clips = append(t.Clips, project.Clip{Start: start, Length: p.Len, Pattern: p.Name})
	m.acur = start + p.Len
	m.dirty = true
	m.trackChanged(m.sel)
	m.status = fmt.Sprintf("Placed %s (linked: edits change every clip of it; u makes one unique).", p.Name)
}
