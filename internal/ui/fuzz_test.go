package ui

import (
	"fmt"
	"math/rand"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// TestRandomKeysNeverBreak mashes keys and clicks across every pane and
// checks the UI never panics and every frame fills the window exactly.
func TestRandomKeysNeverBreak(t *testing.T) {
	keys := []string{"h", "j", "k", "l", "H", "J", "K", "L", "enter", "esc", "tab", "x", "d", "n", "t", "u", "y", "p", "v",
		",", ".", "[", "]", "{", "}", "-", "=", "<", ">", "m", "s", "o", "g", "0", "b", "w", "a", "i", "z", "c",
		"M", "I", "N", "A", "X", "?", "alt+j", "alt+k", "alt+h", "alt+l", "pgup", "pgdown", "R", "C", "(", ")", "T", " "}
	special := map[string]tea.KeyMsg{
		"enter": {Type: tea.KeyEnter}, "esc": {Type: tea.KeyEsc}, "tab": {Type: tea.KeyTab},
		" ": {Type: tea.KeySpace, Runes: []rune{' '}}, "pgup": {Type: tea.KeyPgUp}, "pgdown": {Type: tea.KeyPgDown},
		"ctrl+z": {Type: tea.KeyCtrlZ}, "ctrl+y": {Type: tea.KeyCtrlY}, "ctrl+p": {Type: tea.KeyCtrlP}, "ctrl+a": {Type: tea.KeyCtrlA},
	}
	keys = append(keys, "ctrl+z", "ctrl+y", "ctrl+p", "ctrl+a")
	seeds := int64(4)
	if n, err := strconv.Atoi(os.Getenv("SHED_FUZZ_SEEDS")); err == nil {
		seeds = int64(n) // a longer run: SHED_FUZZ_SEEDS=50 go test -run RandomKeys
	}
	if testing.Short() {
		seeds = 1
	}
	first := int64(1)
	if n, err := strconv.Atoi(os.Getenv("SHED_FUZZ_FROM")); err == nil {
		first = int64(n)
	}
	for seed := first; seed <= seeds; seed++ {
		rng := rand.New(rand.NewSource(seed))
		w, h := 100+rng.Intn(60), 30+rng.Intn(20)
		m := testModel(t, w, h)
		var trail []string
		for i := 0; i < 1500; i++ {
			var msg tea.Msg
			var name string
			switch r := rng.Intn(100); {
			case r < 8:
				msg = tea.MouseMsg{X: rng.Intn(w), Y: rng.Intn(h), Action: tea.MouseActionPress, Button: tea.MouseButtonLeft}
				name = "click"
			case r < 10:
				msg = tea.MouseMsg{X: rng.Intn(w), Y: rng.Intn(h), Button: tea.MouseButtonWheelDown}
				name = "wheel"
			default:
				k := keys[rng.Intn(len(keys))]
				name = k
				if km, ok := special[k]; ok {
					msg = km
				} else if r, ok := strings.CutPrefix(k, "alt+"); ok {
					msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(r), Alt: true}
				} else {
					msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
				}
			}
			if m.cmdOn && rng.Intn(3) == 0 {
				msg, name = tea.KeyMsg{Type: tea.KeyEsc}, "esc(cmd)"
			}
			trail = append(trail, name)
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Log(string(debugStack()))
						t.Fatalf("seed %d step %d: panic %v after %v", seed, i, r, trail[max(0, len(trail)-25):])
					}
				}()
				nm, _ := m.Update(msg)
				m = nm.(Model)
				if i%25 == 0 {
					m.eng.Process(make([]float32, 256), make([]float32, 256))
					nm, _ = m.Update(tickMsg{})
					m = nm.(Model)
				}
				if i%3 != 0 {
					return
				}
				v := m.View()
				lines := strings.Split(v, "\n")
				if len(lines) != h {
					t.Fatalf("seed %d step %d: %d lines, want %d, after %v\n%s", seed, i, len(lines), h, trail[max(0, len(trail)-15):], v)
				}
				for j, l := range lines {
					if lw := lipgloss.Width(l); lw != w {
						t.Fatalf("seed %d step %d: line %d is %d wide, want %d, after %v\n%s", seed, i, j, lw, w, trail[max(0, len(trail)-15):], l)
					}
				}
			}()
		}
		if m.rec.on {
			m.stopRecord()
		}
		if err := m.proj.Validate(); err != nil {
			t.Fatalf("seed %d: project invalid after mashing: %v", seed, err)
		}
		_ = fmt.Sprint()
	}
}

func debugStack() []byte { return debug.Stack() }
