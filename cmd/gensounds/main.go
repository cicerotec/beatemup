// Command gensounds sintetiza efeitos sonoros e músicas PROVISÓRIOS (estilo
// chiptune) em assets/sounds, como arquivos .wav.
//
// Tudo é feito com matemática: ondas quadradas, triangulares, senoides e ruído,
// com envelopes de volume — o mesmo jeito que os chips de som dos consoles
// antigos funcionavam. Serve para o jogo ter som JÁ; depois troque pelos seus
// arquivos (gravados, de bancos gratuitos, ou feitos em sfxr/jsfxr, BeepBox,
// LMMS...) e ajuste o assets/sounds/sounds.json.
//
//	go run ./cmd/gensounds             # gera só os arquivos que ainda não existem
//	go run ./cmd/gensounds -force      # SOBRESCREVE (apaga seus sons!)
//	go run ./cmd/gensounds -only stage # só um arquivo (nome sem extensão)
package main

import (
	"encoding/binary"
	"flag"
	"log"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// 22050 amostras/s em mono: metade do tamanho de 44100 e suficiente para
// chiptune. O jogo converte para 44100 ao carregar.
const sr = 22050

type buf []float64

func newBuf(sec float64) buf { return make(buf, int(sec*sr)) }

// add soma uma amostra; índices além do fim dão a volta (loop sem emenda na música).
func (b buf) add(i int, v float64) { b[i%len(b)] += v }

// ─── Ondas (recebem a fase: 0..1 = um ciclo) ────────────────────────────────

type wave func(phase float64) float64

func sine(p float64) float64     { return math.Sin(2 * math.Pi * p) }
func triangle(p float64) float64 { return 4*math.Abs(p-math.Floor(p)-0.5) - 1 }

// pulse = onda quadrada com "duty" (largura do pulso). 0.5 = cheia, 0.125 = fina/nasal.
func pulse(duty float64) wave {
	return func(p float64) float64 {
		if p-math.Floor(p) < duty {
			return 1
		}
		return -1
	}
}

// ─── Envelopes (t vai de 0 a 1 ao longo do som) ─────────────────────────────

type env func(t float64) float64

func decay(k float64) env     { return func(t float64) float64 { return math.Exp(-k*t) * (1 - t) } }
func fade(t float64) float64  { return 1 - t }
func swell(t float64) float64 { return math.Sin(math.Pi * t) }

// tone: nota com frequência deslizando de f0 até f1 (f0 == f1 = nota fixa).
func tone(b buf, start, dur, f0, f1, vol float64, w wave, e env) {
	n, s0, phase := int(dur*sr), int(start*sr), 0.0
	for i := 0; i < n; i++ {
		t := float64(i) / float64(n)
		phase += f0 * math.Pow(f1/f0, t) / sr
		b.add(s0+i, vol*e(t)*w(phase))
	}
}

// noise: chiado passado por um filtro passa-baixa cujo corte vai de c0 a c1 Hz
// (corte alto = "tss", baixo = "fuff").
func noise(b buf, r *rand.Rand, start, dur, vol, c0, c1 float64, e env) {
	n, s0, y := int(dur*sr), int(start*sr), 0.0
	for i := 0; i < n; i++ {
		t := float64(i) / float64(n)
		a := 1 - math.Exp(-2*math.Pi*(c0+(c1-c0)*t)/sr)
		y += a * (r.Float64()*2 - 1 - y)
		b.add(s0+i, vol*e(t)*y*2)
	}
}

// ─── Notas ──────────────────────────────────────────────────────────────────

// freq converte "A4", "C#5"... em Hz (A4 = 440).
func freq(note string) float64 {
	semis := map[byte]int{'C': 0, 'D': 2, 'E': 4, 'F': 5, 'G': 7, 'A': 9, 'B': 11}
	s, rest := semis[note[0]], note[1:]
	if rest[0] == '#' {
		s, rest = s+1, rest[1:]
	}
	oct := int(rest[0] - '0')
	midi := 12*(oct+1) + s
	return 440 * math.Pow(2, float64(midi-69)/12)
}

// ─── Efeitos ────────────────────────────────────────────────────────────────

func rng() *rand.Rand { return rand.New(rand.NewSource(7)) }

func sfxSwing() buf {
	b := newBuf(0.14)
	noise(b, rng(), 0, 0.14, 0.7, 700, 4500, swell) // "fuuu" subindo
	return b
}

// sfxSpin: três "fuuu" emendados, cada um mais agudo, como algo girando rápido.
func sfxSpin() buf {
	b := newBuf(0.42)
	for i := range 3 {
		k := float64(i)
		noise(b, rng(), k*0.12, 0.18, 0.7, 500+200*k, 3500+900*k, swell)
	}
	return b
}

func sfxHit(pitch float64) func() buf {
	return func() buf {
		b := newBuf(0.16)
		tone(b, 0, 0.13, 170*pitch, 50*pitch, 1, sine, decay(4)) // "pof" grave
		noise(b, rng(), 0, 0.06, 0.8, 7000, 1500, decay(5))      // estalo
		return b
	}
}

func sfxHitHeavy() buf {
	b := newBuf(0.32)
	tone(b, 0, 0.3, 120, 35, 1, sine, decay(3))
	noise(b, rng(), 0, 0.15, 0.9, 5000, 500, decay(4))
	return drive(b, 2.5) // saturação = mais "pancada"
}

func sfxKO() buf {
	b := newBuf(0.6)
	copy(b, sfxHitHeavy())
	tone(b, 0.05, 0.5, 600, 80, 0.3, pulse(0.5), decay(2)) // "piuuu" caindo
	return b
}

func sfxThud() buf {
	b := newBuf(0.22)
	tone(b, 0, 0.2, 85, 30, 1, sine, decay(3))
	noise(b, rng(), 0, 0.1, 0.5, 900, 200, decay(6))
	return b
}

func sfxJump() buf {
	b := newBuf(0.14)
	tone(b, 0, 0.13, 260, 640, 0.5, pulse(0.5), fade)
	return b
}

func sfxWarn() buf {
	b := newBuf(0.1)
	tone(b, 0, 0.035, 1320, 1320, 0.4, pulse(0.25), fade)
	tone(b, 0.05, 0.035, 1320, 1320, 0.4, pulse(0.25), fade)
	return b
}

func sfxHurt() buf {
	b := newBuf(0.22)
	tone(b, 0, 0.2, 520, 140, 0.5, pulse(0.5), decay(2))
	noise(b, rng(), 0, 0.08, 0.6, 5000, 1000, decay(5))
	return b
}

func sfxCursor() buf {
	b := newBuf(0.05)
	tone(b, 0, 0.05, 880, 880, 0.4, pulse(0.5), fade)
	return b
}

// arpeggio: sequência rápida de notas (vinhetas).
func arpeggio(b buf, start float64, notes []string, durs []float64, vol float64, w wave) {
	t := start
	for i, n := range notes {
		tone(b, t, durs[i], freq(n), freq(n), vol, w, decay(1.5))
		t += durs[i]
	}
}

func sfxConfirm() buf {
	b := newBuf(0.35)
	arpeggio(b, 0, []string{"C5", "E5", "G5", "C6"}, []float64{0.05, 0.05, 0.05, 0.2}, 0.4, pulse(0.5))
	return b
}

func sfxGo() buf {
	b := newBuf(0.3)
	tone(b, 0, 0.09, 988, 988, 0.4, pulse(0.5), fade)
	tone(b, 0.14, 0.12, 1318, 1318, 0.4, pulse(0.5), fade)
	return b
}

func sfxStageClear() buf {
	b := newBuf(1.6)
	arpeggio(b, 0, []string{"C5", "E5", "G5", "C6", "G5", "C6"},
		[]float64{0.1, 0.1, 0.1, 0.2, 0.1, 0.9}, 0.35, pulse(0.25))
	tone(b, 0, 1.5, freq("C3"), freq("C3"), 0.5, triangle, decay(1))
	return b
}

func sfxGameOver() buf {
	b := newBuf(2.2)
	arpeggio(b, 0, []string{"E4", "D#4", "D4", "C#4"}, []float64{0.35, 0.35, 0.35, 1.1}, 0.35, pulse(0.5))
	tone(b, 0, 2.1, freq("A2"), freq("A2")*0.97, 0.5, triangle, decay(1))
	return b
}

// ─── Música: um sequenciador simples ────────────────────────────────────────
//
// Cada trilha (canal) é um texto com um "passo" por palavra:
//
//	"A4"  = toca a nota      "-" = segura a nota anterior      "." = silêncio
//
// Com 8 passos por compasso, cada passo é uma colcheia.

type part struct {
	steps   string // as notas
	perBar  int    // passos por compasso (8 = colcheias, 16 = semicolcheias)
	w       wave
	vol     float64
	vibrato bool // leve tremida na altura (deixa a melodia "cantada")
}

type song struct {
	bpm   float64
	bars  int
	parts []part
	drums [3]string // kick, caixa, chimbal: "x" = toca, "." = não (16 por compasso)
}

func (s song) render() buf {
	barSec := 4 * 60 / s.bpm
	b := newBuf(barSec * float64(s.bars))
	for _, p := range s.parts {
		stepSec := barSec / float64(p.perBar)
		toks := strings.Fields(p.steps)
		for i := 0; i < len(toks); i++ {
			if toks[i] == "-" || toks[i] == "." {
				continue
			}
			n := 1
			for i+n < len(toks) && toks[i+n] == "-" {
				n++
			}
			note(b, float64(i)*stepSec, float64(n)*stepSec, freq(toks[i]), p)
		}
	}
	r := rng()
	step := barSec / 16
	hit := func(pat string, f func(t float64)) {
		pat = strings.ReplaceAll(pat, " ", "")
		for i, c := range pat {
			if c == 'x' {
				f(float64(i) * step)
			}
		}
	}
	hit(s.drums[0], func(t float64) { tone(b, t, 0.12, 150, 45, 0.9, sine, decay(3)) })
	hit(s.drums[1], func(t float64) {
		noise(b, r, t, 0.12, 0.45, 6000, 2500, decay(4))
		tone(b, t, 0.06, 220, 160, 0.3, triangle, decay(3))
	})
	hit(s.drums[2], func(t float64) { noise(b, r, t, 0.03, 0.18, 9000, 9000, decay(3)) })
	return b
}

// note toca uma nota com envelope ADSR simplificado: ataque rápido, cai para
// 70% e solta suavemente no fim (sem estalos).
func note(b buf, start, dur, f float64, p part) {
	const attack, release = 0.005, 0.04
	n, s0, phase := int((dur+release)*sr), int(start*sr), 0.0
	for i := 0; i < n; i++ {
		t := float64(i) / sr
		a := 0.7 + 0.3*math.Exp(-t*12)
		if t < attack {
			a = t / attack
		}
		if t > dur {
			a *= 1 - (t-dur)/release
		}
		ff := f
		if p.vibrato && t > 0.15 {
			ff *= 1 + 0.006*math.Sin(2*math.Pi*5.5*t)
		}
		phase += ff / sr
		b.add(s0+i, p.vol*a*p.w(phase))
	}
}

// arp gera semicolcheias subindo e descendo pelas notas de cada acorde.
func arp(chords ...[]string) string {
	var out []string
	for _, c := range chords {
		order := []int{0, 1, 2, 3, 2, 1, 0, 1, 2, 3, 2, 1, 0, 1, 2, 1}
		for _, i := range order {
			out = append(out, c[i%len(c)])
		}
	}
	return strings.Join(out, " ")
}

var (
	chAm = []string{"A3", "C4", "E4", "A4"}
	chF  = []string{"F3", "A3", "C4", "F4"}
	chC  = []string{"C4", "E4", "G4", "C5"}
	chG  = []string{"G3", "B3", "D4", "G4"}
	chE  = []string{"E3", "G#3", "B3", "E4"}
)

func rep(s string, n int) string { return strings.TrimSpace(strings.Repeat(s+" ", n)) }

// Tela de seleção: calma, 100 bpm, Am F C E.
func musicSelect() buf {
	return song{
		bpm: 100, bars: 8,
		parts: []part{
			{perBar: 8, w: pulse(0.25), vol: 0.22, vibrato: true, steps: `
				E5 - - - D5 - C5 -   C5 - - - A4 - - -   G4 - - - C5 - E5 -   D5 - - - B4 - G#4 -
				E5 - - - A5 - G5 E5  F5 - - - E5 - C5 -  D5 - E5 - G5 - - -   G#5 - - - E5 - - .`},
			{perBar: 16, w: pulse(0.125), vol: 0.07, steps: rep(arp(chAm, chF, chC, chE), 2)},
			{perBar: 8, w: triangle, vol: 0.45, steps: rep("A2 - - - A2 - - - F2 - - - F2 - - - C3 - - - C3 - - - E2 - - - E2 - - -", 2)},
		},
		drums: [3]string{
			rep("x . . . . . . . . . . . . . . .", 8),
			rep(". . . . . . . . . . . . . . . .", 8),
			rep(". . . . x . . . . . . . x . . .", 8),
		},
	}.render()
}

// Fase: animada, 150 bpm, Am F C G.
func musicStage() buf {
	bass := func(r1, r2 string) string { return strings.Join([]string{r1, r1, r2, r1, r1, r1, r2, r1}, " ") }
	return song{
		bpm: 150, bars: 8,
		parts: []part{
			{perBar: 8, w: pulse(0.25), vol: 0.2, vibrato: true, steps: `
				A4 - C5 - E5 - D5 C5   C5 - A4 - F4 - A4 C5   E5 - G5 - E5 D5 C5 -   D5 - B4 - G4 - - .
				A4 - C5 - E5 - A5 -    G5 F5 E5 - C5 - A4 -   G4 - C5 - E5 - G5 -    F5 - E5 - D5 - B4 -`},
			{perBar: 16, w: pulse(0.125), vol: 0.06, steps: rep(arp(chAm, chF, chC, chG), 2)},
			{perBar: 8, w: triangle, vol: 0.55, steps: rep(strings.Join([]string{
				bass("A2", "A3"), bass("F2", "F3"), bass("C3", "C4"), bass("G2", "G3")}, " "), 2)},
		},
		drums: [3]string{
			rep("x . . . . . . . x . x . . . . .", 8),
			rep(". . . . x . . . . . . . x . . .", 7) + " . . . . x . . . . . . . x x x x", // virada no fim
			rep("x . x . x . x . x . x . x . x .", 8),
		},
	}.render()
}

// ─── Saída ──────────────────────────────────────────────────────────────────

// drive satura o som (tanh): mais "peso" sem estourar.
func drive(b buf, k float64) buf {
	for i, v := range b {
		b[i] = math.Tanh(v*k) / math.Tanh(k)
	}
	return b
}

// normalize ajusta o volume para o pico ficar em `peak` (o volume final de
// cada som é controlado no sounds.json).
func normalize(b buf, peak float64) buf {
	m := 0.0
	for _, v := range b {
		m = math.Max(m, math.Abs(v))
	}
	if m > 0 {
		for i := range b {
			b[i] *= peak / m
		}
	}
	return b
}

// writeWAV grava PCM 16 bits mono. O formato WAV é só um cabeçalho de 44 bytes
// seguido das amostras.
func writeWAV(path string, b buf) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data := make([]byte, 2*len(b))
	for i, v := range b {
		binary.LittleEndian.PutUint16(data[2*i:], uint16(int16(math.Max(-1, math.Min(1, v))*32767)))
	}
	h := make([]byte, 44)
	copy(h[0:], "RIFF")
	binary.LittleEndian.PutUint32(h[4:], uint32(36+len(data)))
	copy(h[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(h[16:], 16) // tamanho do bloco fmt
	binary.LittleEndian.PutUint16(h[20:], 1)  // PCM
	binary.LittleEndian.PutUint16(h[22:], 1)  // mono
	binary.LittleEndian.PutUint32(h[24:], sr)
	binary.LittleEndian.PutUint32(h[28:], sr*2) // bytes por segundo
	binary.LittleEndian.PutUint16(h[32:], 2)    // bytes por amostra
	binary.LittleEndian.PutUint16(h[34:], 16)   // bits
	copy(h[36:], "data")
	binary.LittleEndian.PutUint32(h[40:], uint32(len(data)))
	return os.WriteFile(path, append(h, data...), 0o644)
}

var generators = map[string]func() buf{
	"sfx/swing.wav":       sfxSwing,
	"sfx/spin.wav":        sfxSpin,
	"sfx/hit1.wav":        sfxHit(1),
	"sfx/hit2.wav":        sfxHit(1.15),
	"sfx/hit3.wav":        sfxHit(0.88),
	"sfx/hit_heavy.wav":   sfxHitHeavy,
	"sfx/ko.wav":          sfxKO,
	"sfx/thud.wav":        sfxThud,
	"sfx/jump.wav":        sfxJump,
	"sfx/warn.wav":        sfxWarn,
	"sfx/hurt.wav":        sfxHurt,
	"sfx/cursor.wav":      sfxCursor,
	"sfx/confirm.wav":     sfxConfirm,
	"sfx/go.wav":          sfxGo,
	"sfx/stage_clear.wav": sfxStageClear,
	"sfx/game_over.wav":   sfxGameOver,
	"music/select.wav":    musicSelect,
	"music/stage.wav":     musicStage,
}

func main() {
	dir := flag.String("dir", filepath.Join("assets", "sounds"), "pasta de sons")
	force := flag.Bool("force", false, "sobrescreve arquivos existentes (CUIDADO: apaga seus sons)")
	only := flag.String("only", "", "gera só este arquivo (nome sem extensão, ex.: hit1, stage)")
	flag.Parse()

	names := make([]string, 0, len(generators))
	for n := range generators {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, name := range names {
		base := strings.TrimSuffix(filepath.Base(name), ".wav")
		if *only != "" && base != *only {
			continue
		}
		out := filepath.Join(*dir, filepath.FromSlash(name))
		if _, err := os.Stat(out); err == nil && !*force {
			log.Printf("%s já existe, mantendo (use -force para sobrescrever)", out)
			continue
		}
		b := normalize(generators[name](), 0.9)
		if err := writeWAV(out, b); err != nil {
			log.Fatal(err)
		}
		log.Printf("gerado %s (%.1fs)", out, float64(len(b))/sr)
	}
}
