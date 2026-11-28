package inst

import "testing"

func TestKitEveryPieceSoundsAndEnds(t *testing.T) {
	for pc := Piece(0); pc < NumPieces; pc++ {
		k := NewKit(48000, DefaultKit())
		k.NoteOn(PieceInfo[pc].Note, 120)
		l, _ := render(k, 4800)
		if p := peak(l); p < 0.02 || p > 1.2 {
			t.Errorf("%s: peak %v", PieceInfo[pc].Name, p)
		}
		render(k, 48000*3)
		if k.voices[pc].on {
			t.Errorf("%s: still on after 3 s", PieceInfo[pc].Name)
		}
	}
}

func TestKitIgnoresUnknownAndMuted(t *testing.T) {
	p := DefaultKit()
	p.Pieces[Kick].Mute = true
	k := NewKit(48000, p)
	k.NoteOn(36, 127)
	k.NoteOn(61, 127)
	if l, _ := render(k, 1024); peak(l) != 0 {
		t.Fatal("muted/unknown note made sound")
	}
}

func TestHatChokesOpenHat(t *testing.T) {
	k := NewKit(48000, DefaultKit())
	k.NoteOn(46, 100)
	render(k, 100)
	k.NoteOn(42, 100)
	if k.voices[OpenHat].on {
		t.Fatal("closed hat did not choke open hat")
	}
}

func TestKitDeterministicAndNoAllocs(t *testing.T) {
	a, b := NewKit(48000, DefaultKit()), NewKit(48000, DefaultKit())
	a.NoteOn(38, 100)
	b.NoteOn(38, 100)
	la, _ := render(a, 2048)
	lb, _ := render(b, 2048)
	for i := range la {
		if la[i] != lb[i] {
			t.Fatal("kit render not deterministic")
		}
	}
	l, r := make([]float32, 256), make([]float32, 256)
	if n := testing.AllocsPerRun(100, func() { a.NoteOn(39, 90); a.Render(l, r) }); n != 0 {
		t.Fatalf("%v allocs", n)
	}
}
