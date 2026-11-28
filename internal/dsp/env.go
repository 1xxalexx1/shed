package dsp

import "math"

// EnvStage is the current segment of an ADSR envelope.
type EnvStage int

const (
	EnvIdle EnvStage = iota
	EnvAttack
	EnvDecay
	EnvSustain
	EnvRelease
)

// ADSR is a linear-attack, exponential decay/release envelope. Times are in
// seconds, Sustain is a level in [0, 1].
type ADSR struct {
	Attack, Decay, Sustain, Release float64

	stage EnvStage
	level float64
	decK  float64 // per-sample multiplier during decay
	relK  float64 // per-sample multiplier during release
}

// expCoef returns the per-sample multiplier that decays by ~60 dB over secs.
func expCoef(secs, sr float64) float64 {
	n := secs * sr
	if n < 1 {
		return 0
	}
	// 0.001 = -60 dB
	return math.Exp(math.Log(0.001) / n)
}

// Gate starts the attack stage from the current level (legato-safe).
func (e *ADSR) Gate(sr float64) {
	e.stage = EnvAttack
	e.decK = expCoef(e.Decay, sr)
}

// Ungate starts the release stage from the current level.
func (e *ADSR) Ungate(sr float64) {
	if e.stage == EnvIdle {
		return
	}
	e.stage = EnvRelease
	e.relK = expCoef(e.Release, sr)
}

// Kill drops the envelope to silence immediately.
func (e *ADSR) Kill() { e.stage, e.level = EnvIdle, 0 }

// Stage reports the current stage.
func (e *ADSR) Stage() EnvStage { return e.stage }

// Level reports the current output level.
func (e *ADSR) Level() float64 { return e.level }

// Active reports whether the envelope is producing sound.
func (e *ADSR) Active() bool { return e.stage != EnvIdle }

// Next advances one sample and returns the level.
func (e *ADSR) Next(sr float64) float64 {
	switch e.stage {
	case EnvAttack:
		if e.Attack*sr < 1 {
			e.level = 1
		} else {
			e.level += 1 / (e.Attack * sr)
		}
		if e.level >= 1 {
			e.level = 1
			e.stage = EnvDecay
		}
	case EnvDecay:
		e.level = e.Sustain + (e.level-e.Sustain)*e.decK
		if e.level-e.Sustain < 1e-4 {
			e.level = e.Sustain
			e.stage = EnvSustain
		}
	case EnvSustain:
		e.level = e.Sustain
		if e.Sustain <= 0 {
			e.stage = EnvIdle
		}
	case EnvRelease:
		e.level *= e.relK
		if e.level < 0.001 { // -60 dB: Release is the time to here from full
			e.level = 0
			e.stage = EnvIdle
		}
	}
	return e.level
}
