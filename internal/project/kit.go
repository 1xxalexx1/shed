package project

import (
	"fmt"

	"github.com/1xxalexx1/shed/internal/dsp"
	"github.com/1xxalexx1/shed/internal/inst"
)

// KitPiece is the on-disk form of one kit row.
type KitPiece struct {
	Tune    float64 `toml:"tune"`
	Decay   float64 `toml:"decay"`
	LevelDB float64 `toml:"level_db"`
	Mute    bool    `toml:"mute"`
}

// Kit is the on-disk form of inst.KitParams. Named fields keep file order
// stable and readable.
type Kit struct {
	GainDB  float64  `toml:"gain_db"`
	Kick    KitPiece `toml:"kick"`
	Snare   KitPiece `toml:"snare"`
	Clap    KitPiece `toml:"clap"`
	Hat     KitPiece `toml:"hat"`
	OpenHat KitPiece `toml:"ohat"`
	TomLow  KitPiece `toml:"tomlo"`
	TomHigh KitPiece `toml:"tomhi"`
}

// Pieces returns pointers to each row, in inst.Piece order.
func (k *Kit) Pieces() [inst.NumPieces]*KitPiece {
	return [inst.NumPieces]*KitPiece{&k.Kick, &k.Snare, &k.Clap, &k.Hat, &k.OpenHat, &k.TomLow, &k.TomHigh}
}

// KitToDisk converts runtime params to their file form.
func KitToDisk(p inst.KitParams) *Kit {
	k := &Kit{GainDB: round(dsp.GainToDb(p.Gain), 2)}
	for i, d := range k.Pieces() {
		pp := p.Pieces[i]
		*d = KitPiece{Tune: pp.Tune, Decay: pp.Decay, LevelDB: round(dsp.GainToDb(pp.Level), 2), Mute: pp.Mute}
	}
	return k
}

// Params converts the file form to runtime params.
func (k *Kit) Params() (inst.KitParams, error) {
	p := inst.KitParams{Gain: dsp.DbToGain(k.GainDB)}
	for i, d := range k.Pieces() {
		if d.Decay < 0.1 || d.Decay > 4 {
			return p, fmt.Errorf("kit %s: decay %v out of range 0.1-4", inst.PieceInfo[i].Name, d.Decay)
		}
		if d.Tune < -24 || d.Tune > 24 {
			return p, fmt.Errorf("kit %s: tune %v out of range -24..24", inst.PieceInfo[i].Name, d.Tune)
		}
		p.Pieces[i] = inst.PieceParams{Tune: d.Tune, Decay: d.Decay, Level: dsp.DbToGain(d.LevelDB), Mute: d.Mute}
	}
	return p, nil
}
