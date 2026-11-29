// Package smf reads and writes Standard MIDI Files (format 0 and 1).
package smf

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
)

// Note is one note in absolute ticks of the file's resolution.
type Note struct {
	Tick, Len int64
	Pitch     int
	Vel       int
	Channel   int // 0-15; drums are 9
}

// Track is one MIDI track.
type Track struct {
	Name  string
	Notes []Note
}

// File is a whole MIDI file.
type File struct {
	PPQ     int     // ticks per quarter note
	BPM     float64 // first tempo in the file (120 if none)
	Beats   int     // beats per bar from the first time signature (4 if none)
	Tracks  []Track
	Markers []Marker // marker meta events, from any track
}

// Marker is a named point in the file.
type Marker struct {
	Tick int64
	Name string
}

// ---- writing --------------------------------------------------------------

func vlq(b *bytes.Buffer, v uint32) {
	var tmp [5]byte
	i := len(tmp) - 1
	tmp[i] = byte(v & 0x7f)
	for v >>= 7; v > 0; v >>= 7 {
		i--
		tmp[i] = byte(v&0x7f) | 0x80
	}
	b.Write(tmp[i:])
}

type ev struct {
	tick int64
	off  bool // note-offs sort before note-ons at the same tick
	data []byte
}

func trackChunk(evs []ev) []byte {
	sort.SliceStable(evs, func(i, j int) bool {
		if evs[i].tick != evs[j].tick {
			return evs[i].tick < evs[j].tick
		}
		return evs[i].off && !evs[j].off
	})
	var b bytes.Buffer
	var last int64
	for _, e := range evs {
		vlq(&b, uint32(e.tick-last))
		last = e.tick
		b.Write(e.data)
	}
	b.Write([]byte{0, 0xff, 0x2f, 0}) // end of track
	var out bytes.Buffer
	out.WriteString("MTrk")
	binary.Write(&out, binary.BigEndian, uint32(b.Len()))
	out.Write(b.Bytes())
	return out.Bytes()
}

func meta(typ byte, data []byte) []byte {
	var b bytes.Buffer
	b.Write([]byte{0xff, typ})
	vlq(&b, uint32(len(data)))
	b.Write(data)
	return b.Bytes()
}

// Encode writes f as a format 1 file: a tempo track, then one per track.
func (f *File) Encode() []byte {
	var out bytes.Buffer
	out.WriteString("MThd")
	binary.Write(&out, binary.BigEndian, uint32(6))
	binary.Write(&out, binary.BigEndian, uint16(1))
	binary.Write(&out, binary.BigEndian, uint16(len(f.Tracks)+1))
	binary.Write(&out, binary.BigEndian, uint16(f.PPQ))
	us := uint32(60e6/f.BPM + 0.5)
	beats := f.Beats
	if beats <= 0 {
		beats = 4
	}
	tempo := []ev{
		{0, false, meta(0x51, []byte{byte(us >> 16), byte(us >> 8), byte(us)})},
		{0, false, meta(0x58, []byte{byte(beats), 2, 24, 8})},
	}
	for _, mk := range f.Markers {
		tempo = append(tempo, ev{mk.Tick, false, meta(0x06, []byte(mk.Name))})
	}
	out.Write(trackChunk(tempo))
	for _, t := range f.Tracks {
		evs := []ev{{0, false, meta(0x03, []byte(t.Name))}}
		for _, n := range t.Notes {
			ch := byte(n.Channel & 0x0f)
			p, v := byte(min(127, max(0, n.Pitch))), byte(min(127, max(1, n.Vel)))
			evs = append(evs, ev{n.Tick, false, []byte{0x90 | ch, p, v}}, ev{n.Tick + max(1, n.Len), true, []byte{0x80 | ch, p, 0}})
		}
		out.Write(trackChunk(evs))
	}
	return out.Bytes()
}

// WriteFile encodes f to path.
func (f *File) WriteFile(path string) error { return os.WriteFile(path, f.Encode(), 0o644) }

// ---- reading --------------------------------------------------------------

// ReadFile parses a MIDI file.
func ReadFile(path string) (*File, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Decode(b)
}

func readVLQ(r *bufio.Reader) (uint32, error) {
	var v uint32
	for i := 0; i < 4; i++ {
		c, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		v = v<<7 | uint32(c&0x7f)
		if c&0x80 == 0 {
			return v, nil
		}
	}
	return 0, errors.New("bad variable-length number")
}

// Decode parses a MIDI file from memory.
func Decode(b []byte) (*File, error) {
	if len(b) < 14 || string(b[:4]) != "MThd" {
		return nil, errors.New("not a MIDI file")
	}
	hl := binary.BigEndian.Uint32(b[4:8])
	if hl < 6 || int(8+hl) > len(b) {
		return nil, errors.New("bad MIDI header")
	}
	format := binary.BigEndian.Uint16(b[8:10])
	ntrk := int(binary.BigEndian.Uint16(b[10:12]))
	div := binary.BigEndian.Uint16(b[12:14])
	if div&0x8000 != 0 {
		return nil, errors.New("SMPTE-timed MIDI files aren't supported")
	}
	if format > 1 {
		return nil, fmt.Errorf("MIDI format %d isn't supported (0 and 1 are)", format)
	}
	f := &File{PPQ: int(div), BPM: 0, Beats: 0}
	if f.PPQ == 0 {
		return nil, errors.New("MIDI file has zero resolution")
	}
	pos := int(8 + hl)
	for i := 0; i < ntrk && pos+8 <= len(b); i++ {
		id, n := string(b[pos:pos+4]), int(binary.BigEndian.Uint32(b[pos+4:pos+8]))
		pos += 8
		if pos+n > len(b) {
			return nil, errors.New("MIDI track runs past the end of the file")
		}
		if id != "MTrk" {
			pos += n
			i--
			continue
		}
		ts, err := f.decodeTrack(b[pos : pos+n])
		if err != nil {
			return nil, fmt.Errorf("track %d: %w", i+1, err)
		}
		f.Tracks = append(f.Tracks, ts...)
		pos += n
	}
	if f.BPM == 0 {
		f.BPM = 120
	}
	if f.Beats == 0 {
		f.Beats = 4
	}
	return f, nil
}

// decodeTrack returns one Track per channel used (format 0 files put
// everything in one track).
func (f *File) decodeTrack(data []byte) ([]Track, error) {
	r := bufio.NewReader(bytes.NewReader(data))
	var tick int64
	var status byte
	name := ""
	type key struct{ ch, pitch int }
	open := map[key]Note{}
	byCh := map[int][]Note{}
	for {
		d, err := readVLQ(r)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		tick += int64(d)
		c, err := r.ReadByte()
		if err != nil {
			return nil, err
		}
		if c&0x80 != 0 {
			if c < 0xf0 {
				status = c
			}
		} else {
			if status == 0 {
				return nil, errors.New("running status with no status")
			}
			r.UnreadByte()
			c = status
		}
		switch {
		case c == 0xff:
			typ, _ := r.ReadByte()
			n, err := readVLQ(r)
			if err != nil {
				return nil, err
			}
			buf := make([]byte, n)
			if _, err := io.ReadFull(r, buf); err != nil {
				return nil, err
			}
			switch {
			case typ == 0x2f:
				goto done
			case typ == 0x03 && name == "":
				name = string(buf)
			case typ == 0x51 && n == 3 && f.BPM == 0:
				us := int(buf[0])<<16 | int(buf[1])<<8 | int(buf[2])
				if us > 0 {
					f.BPM = 60e6 / float64(us)
				}
			case typ == 0x06 && n > 0:
				f.Markers = append(f.Markers, Marker{Tick: tick, Name: string(buf)})
			case typ == 0x58 && n >= 2 && f.Beats == 0:
				f.Beats = int(buf[0])
			}
		case c == 0xf0 || c == 0xf7:
			n, err := readVLQ(r)
			if err != nil {
				return nil, err
			}
			r.Discard(int(n))
		default:
			ch := int(c & 0x0f)
			var a, v byte
			a, _ = r.ReadByte()
			switch c & 0xf0 {
			case 0xc0, 0xd0: // one data byte
				continue
			}
			v, err = r.ReadByte()
			if err != nil {
				return nil, err
			}
			if a&0x80 != 0 || v&0x80 != 0 {
				return nil, errors.New("bad MIDI data byte")
			}
			k := key{ch, int(a)}
			switch {
			case c&0xf0 == 0x90 && v > 0:
				if n, ok := open[k]; ok { // retrigger: close the old one
					n.Len = max(1, tick-n.Tick)
					byCh[ch] = append(byCh[ch], n)
				}
				open[k] = Note{Tick: tick, Pitch: int(a), Vel: int(v), Channel: ch}
			case c&0xf0 == 0x80 || c&0xf0 == 0x90:
				if n, ok := open[k]; ok {
					n.Len = max(1, tick-n.Tick)
					byCh[ch] = append(byCh[ch], n)
					delete(open, k)
				}
			}
		}
	}
done:
	for _, n := range open { // never released: end at the last event
		n.Len = max(1, tick-n.Tick)
		byCh[n.Channel] = append(byCh[n.Channel], n)
	}
	var chs []int
	for ch := range byCh {
		chs = append(chs, ch)
	}
	sort.Ints(chs)
	var out []Track
	for _, ch := range chs {
		ns := byCh[ch]
		sort.SliceStable(ns, func(i, j int) bool {
			if ns[i].Tick != ns[j].Tick {
				return ns[i].Tick < ns[j].Tick
			}
			return ns[i].Pitch < ns[j].Pitch
		})
		nm := name
		if len(chs) > 1 || nm == "" {
			nm = fmt.Sprintf("%sch%d", map[bool]string{true: name + " ", false: ""}[name != ""], ch+1)
		}
		out = append(out, Track{Name: nm, Notes: ns})
	}
	return out, nil
}
