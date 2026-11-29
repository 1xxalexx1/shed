package smf

import (
	"testing"
)

func TestRoundTrip(t *testing.T) {
	in := &File{PPQ: 960, BPM: 93, Beats: 3, Markers: []Marker{{0, "intro"}, {2880, "drop"}}, Tracks: []Track{
		{Name: "Bass", Notes: []Note{{0, 480, 45, 100, 0}, {480, 480, 48, 90, 0}, {480, 960, 52, 80, 0}}},
		{Name: "Drums", Notes: []Note{{0, 120, 36, 120, 9}, {960, 120, 38, 110, 9}}},
	}}
	out, err := Decode(in.Encode())
	if err != nil {
		t.Fatal(err)
	}
	if out.PPQ != 960 || int(out.BPM+0.5) != 93 || out.Beats != 3 || len(out.Tracks) != 2 || len(out.Markers) != 2 || out.Markers[1] != in.Markers[1] {
		t.Fatalf("%+v", out)
	}
	for i := range in.Tracks {
		a, b := in.Tracks[i], out.Tracks[i]
		if a.Name != b.Name || len(a.Notes) != len(b.Notes) {
			t.Fatalf("track %d: %+v vs %+v", i, a, b)
		}
		for j := range a.Notes {
			if a.Notes[j] != b.Notes[j] {
				t.Fatalf("track %d note %d: %+v vs %+v", i, j, a.Notes[j], b.Notes[j])
			}
		}
	}
}

func TestFormat0SplitsChannelsAndRunningStatus(t *testing.T) {
	// Format 0, PPQ 96: running-status note-ons on two channels, a
	// velocity-0 note-off, a program change, and no tempo (defaults to 120).
	trk := []byte{
		0x00, 0xC0, 0x05, // program change, one data byte
		0x00, 0x90, 60, 100,
		0x00, 64, 90, // running status
		0x00, 0x99, 36, 127,
		0x60, 0x90, 60, 0, // vel-0 note-off after 96 ticks
		0x00, 64, 0,
		0x00, 0x89, 36, 0,
		0x00, 0xFF, 0x2F, 0x00,
	}
	b := []byte("MThd\x00\x00\x00\x06\x00\x00\x00\x01\x00\x60MTrk")
	b = append(b, 0, 0, 0, byte(len(trk)))
	b = append(b, trk...)
	f, err := Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	if f.BPM != 120 || len(f.Tracks) != 2 || len(f.Tracks[0].Notes) != 2 || f.Tracks[1].Notes[0].Channel != 9 {
		t.Fatalf("%+v", f)
	}
	if n := f.Tracks[0].Notes[0]; n.Len != 96 || n.Pitch != 60 {
		t.Fatalf("note %+v", n)
	}
}

func TestDecodeRejectsJunk(t *testing.T) {
	for _, b := range [][]byte{nil, []byte("RIFF...."), []byte("MThd\x00\x00\x00\x06\x00\x01\x00\x01\xE7\x28")} {
		if _, err := Decode(b); err == nil {
			t.Errorf("accepted %q", b)
		}
	}
}

func FuzzDecode(f *testing.F) {
	in := &File{PPQ: 96, BPM: 120, Tracks: []Track{{Name: "a", Notes: []Note{{0, 10, 60, 100, 0}, {5, 10, 36, 90, 9}}}}}
	f.Add(in.Encode())
	f.Add([]byte("MThd\x00\x00\x00\x06\x00\x00\x00\x01\x00\x60MTrk\x00\x00\x00\x04\x00\xff\x2f\x00"))
	f.Fuzz(func(t *testing.T, b []byte) {
		mf, err := Decode(b)
		if err != nil {
			return
		}
		for _, tr := range mf.Tracks {
			for _, n := range tr.Notes {
				if n.Len < 1 || n.Pitch < 0 || n.Pitch > 127 {
					t.Fatalf("bad note %+v", n)
				}
			}
		}
		mf.Encode() // whatever decodes must encode
	})
}
