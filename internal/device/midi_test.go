package device

import (
	"os"
	"reflect"
	"testing"
	"time"
)

func feed(b ...byte) []MIDIMsg {
	var p MIDIParser
	var out []MIDIMsg
	p.Feed(b, func(m MIDIMsg) { out = append(out, m) })
	return out
}

func TestMIDIParser(t *testing.T) {
	on := func(n, v uint8) MIDIMsg { return MIDIMsg{Kind: MIDINoteOn, Data: n, Value: v} }
	off := func(n uint8) MIDIMsg { return MIDIMsg{Kind: MIDINoteOff, Data: n} }
	for name, tc := range map[string]struct {
		in   []byte
		want []MIDIMsg
	}{
		"note on/off":          {[]byte{0x90, 60, 100, 0x80, 60, 0}, []MIDIMsg{on(60, 100), off(60)}},
		"running status":       {[]byte{0x90, 60, 100, 64, 90, 60, 0}, []MIDIMsg{on(60, 100), on(64, 90), off(60)}},
		"clock inside a note":  {[]byte{0x90, 60, 0xF8, 100}, []MIDIMsg{on(60, 100)}},
		"sysex skipped":        {[]byte{0xF0, 1, 2, 3, 0xF7, 0x90, 62, 80}, []MIDIMsg{on(62, 80)}},
		"sustain":              {[]byte{0xB0, 64, 127, 64, 0}, []MIDIMsg{{Kind: MIDISustain, Data: 64, Value: 127}, {Kind: MIDISustain, Data: 64}}},
		"program change, bend": {[]byte{0xC0, 5, 0xE0, 0, 64, 0x90, 61, 1}, []MIDIMsg{on(61, 1)}},
		"stray data ignored":   {[]byte{60, 100, 0x91, 67, 20}, []MIDIMsg{{Kind: MIDINoteOn, Channel: 1, Data: 67, Value: 20}}},
	} {
		if got := feed(tc.in...); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %+v want %+v", name, got, tc.want)
		}
	}
	// Split across reads.
	var p MIDIParser
	var got []MIDIMsg
	for _, b := range []byte{0x90, 60, 100} {
		p.Feed([]byte{b}, func(m MIDIMsg) { got = append(got, m) })
	}
	if len(got) != 1 || got[0] != on(60, 100) {
		t.Fatalf("split: %+v", got)
	}
}

func TestMIDIInputReads(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	in := &MIDIInput{Name: "test", rc: r}
	ch := make(chan MIDIMsg, 8)
	in.Listen(ch)
	w.Write([]byte{0x90, 60, 100})
	select {
	case m := <-ch:
		if m.Kind != MIDINoteOn || m.Data != 60 || m.Port != "test" {
			t.Fatalf("got %+v", m)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no message")
	}
	w.Close()
	in.Close()
}

func TestRing(t *testing.T) {
	r := newRing(8)
	if n := r.push([]float32{1, 2, 3, 4, 5, 6}); n != 6 {
		t.Fatal(n)
	}
	out := make([]float32, 4)
	if n := r.pop(out); n != 4 || out[0] != 1 || out[3] != 4 {
		t.Fatal(out)
	}
	if n := r.push([]float32{7, 8, 9, 10, 11, 12, 13}); n != 6 { // 2 left + 6 free
		t.Fatalf("pushed %d", n)
	}
	got := make([]float32, 16)
	if n := r.pop(got); n != 8 || got[0] != 5 || got[7] != 12 {
		t.Fatalf("wrap: %v", got[:n])
	}
}
