package main

// ─── Como funciona o som no Ebitengine ──────────────────────────────────────
//
// Existe UM audio.Context para o jogo inteiro, com uma taxa de amostragem fixa
// (44100 amostras por segundo). Todo arquivo é decodificado e convertido para
// essa taxa ao carregar.
//
// Há dois jeitos de tocar, e usamos cada um para uma coisa:
//
//   - EFEITOS (sfx): curtos e tocados muitas vezes. Decodificamos o arquivo
//     UMA vez para bytes PCM crus e, a cada soco, criamos um player barato a
//     partir desses bytes. Vários podem tocar ao mesmo tempo (o mixer soma).
//
//   - MÚSICA: longa. Não vale guardar tudo descompactado; tocamos como
//     "stream" (decodifica enquanto toca) dentro de um audio.InfiniteLoop,
//     que volta ao início sozinho quando acaba.
//
// Os nomes e arquivos ficam em assets/sounds/sounds.json. Formatos aceitos:
// .wav, .ogg (melhor para música: pequeno) e .mp3.

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"math/rand"
	"path"
	"strings"

	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/audio/mp3"
	"github.com/hajimehoshi/ebiten/v2/audio/vorbis"
	"github.com/hajimehoshi/ebiten/v2/audio/wav"
)

const sampleRate = 44100

// Nomes dos efeitos usados pelo código. Todos precisam existir no sounds.json.
const (
	SfxSwing      = "swing"       // golpe cortando o ar
	SfxSpin       = "spin"        // especial giratório
	SfxHit        = "hit"         // golpe acertou
	SfxHitHeavy   = "hit_heavy"   // golpe que derruba
	SfxKO         = "ko"          // inimigo nocauteado
	SfxThud       = "thud"        // corpo batendo no chão
	SfxJump       = "jump"        // pulo
	SfxWarn       = "warn"        // inimigo vai atacar (o "!")
	SfxHurt       = "hurt"        // jogador apanhou
	SfxCursor     = "cursor"      // mexeu na seleção
	SfxConfirm    = "confirm"     // escolheu personagem
	SfxGo         = "go"          // onda vencida, pode avançar
	SfxStageClear = "stage_clear" // fase concluída
	SfxGameOver   = "game_over"   // fim de jogo
)

var requiredSfx = []string{SfxSwing, SfxSpin, SfxHit, SfxHitHeavy, SfxKO, SfxThud, SfxJump,
	SfxWarn, SfxHurt, SfxCursor, SfxConfirm, SfxGo, SfxStageClear, SfxGameOver}

// Músicas usadas pelo código.
const (
	MusicSelect = "select"
	MusicStage  = "stage"
)

var requiredMusic = []string{MusicSelect, MusicStage}

// soundManifest = o sounds.json.
type soundManifest struct {
	SFX map[string]struct {
		Files  []string `json:"files"`  // mais de um = sorteia (evita repetição cansativa)
		Volume *float64 `json:"volume"` // 0 a 1; se omitido, 1
	} `json:"sfx"`
	Music map[string]struct {
		File   string   `json:"file"`
		Volume *float64 `json:"volume"`
	} `json:"music"`
}

type sfx struct {
	variants [][]byte // PCM já decodificado de cada arquivo
	volume   float64
	last     int
}

type track struct {
	file   string
	data   []byte // arquivo ainda codificado; decodificado ao tocar
	volume float64
}

type Audio struct {
	ctx   *audio.Context
	sfx   map[string]*sfx
	music map[string]*track

	current     *audio.Player // música tocando agora
	currentName string
	muted       bool
}

func LoadAudio() (*Audio, error) {
	const dir = "assets/sounds"
	var m soundManifest
	if err := readJSON(path.Join(dir, "sounds.json"), &m); err != nil {
		return nil, err
	}
	a := &Audio{
		ctx:   audio.NewContext(sampleRate),
		sfx:   map[string]*sfx{},
		music: map[string]*track{},
	}

	for name, def := range m.SFX {
		if len(def.Files) == 0 {
			return nil, fmt.Errorf("sfx %q: precisa de pelo menos um arquivo em \"files\"", name)
		}
		s := &sfx{volume: volumeOr1(def.Volume), last: -1}
		for _, f := range def.Files {
			pcm, err := decodeAll(path.Join(dir, f))
			if err != nil {
				return nil, fmt.Errorf("sfx %q: %w", name, err)
			}
			s.variants = append(s.variants, pcm)
		}
		a.sfx[name] = s
	}

	for name, def := range m.Music {
		file := path.Join(dir, def.File)
		data, err := readSound(file)
		if err != nil {
			return nil, fmt.Errorf("música %q: %w", name, err)
		}
		if _, err := decode(file, data); err != nil { // confere já, para não falhar no meio do jogo
			return nil, fmt.Errorf("música %q: %w", name, err)
		}
		a.music[name] = &track{file: file, data: data, volume: volumeOr1(def.Volume)}
	}

	for _, n := range requiredSfx {
		if a.sfx[n] == nil {
			return nil, fmt.Errorf("sounds.json: falta o efeito %q", n)
		}
	}
	for _, n := range requiredMusic {
		if a.music[n] == nil {
			return nil, fmt.Errorf("sounds.json: falta a música %q", n)
		}
	}
	return a, nil
}

// Play toca um efeito. Seguro de chamar com a == nil (jogo sem som).
func (a *Audio) Play(name string) {
	if a == nil || a.muted {
		return
	}
	s := a.sfx[name]
	if s == nil {
		return
	}
	// Sorteia uma variação, sem repetir a última (se houver mais de uma).
	i := rand.Intn(len(s.variants))
	if len(s.variants) > 1 && i == s.last {
		i = (i + 1) % len(s.variants)
	}
	s.last = i
	p := a.ctx.NewPlayerFromBytes(s.variants[i])
	p.SetVolume(s.volume)
	p.Play()
}

// PlayMusic troca a música de fundo. Chamar de novo com a mesma música não
// faz nada, então dá para chamar todo frame. "" = silêncio.
func (a *Audio) PlayMusic(name string) {
	if a == nil || name == a.currentName {
		return
	}
	a.stopMusic()
	t := a.music[name]
	if t == nil {
		return
	}
	s, err := decode(t.file, t.data)
	if err != nil {
		log.Printf("música %q: %v", name, err)
		return
	}
	p, err := a.ctx.NewPlayer(audio.NewInfiniteLoop(s, s.Length()))
	if err != nil {
		log.Printf("música %q: %v", name, err)
		return
	}
	a.current, a.currentName = p, name
	a.applyMusicVolume()
	p.Play()
}

func (a *Audio) stopMusic() {
	if a.current != nil {
		a.current.Close()
		a.current = nil
	}
	a.currentName = ""
}

// ToggleMute liga/desliga todo o som (tecla M).
func (a *Audio) ToggleMute() {
	if a == nil {
		return
	}
	a.muted = !a.muted
	a.applyMusicVolume()
}

func (a *Audio) Muted() bool { return a != nil && a.muted }

func (a *Audio) applyMusicVolume() {
	if a.current == nil {
		return
	}
	v := a.music[a.currentName].volume
	if a.muted {
		v = 0 // a música continua andando, só fica muda
	}
	a.current.SetVolume(v)
}

// ─── Decodificação ──────────────────────────────────────────────────────────

type stream interface {
	io.ReadSeeker
	Length() int64
}

func readSound(file string) ([]byte, error) {
	data, err := assets.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("%w (gere sons provisórios com: go run ./cmd/gensounds)", err)
	}
	return data, nil
}

// decode escolhe o decodificador pela extensão e converte para sampleRate.
func decode(file string, data []byte) (stream, error) {
	r := bytes.NewReader(data)
	switch strings.ToLower(path.Ext(file)) {
	case ".wav":
		s, err := wav.DecodeWithSampleRate(sampleRate, r)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		return s, nil
	case ".ogg":
		s, err := vorbis.DecodeWithSampleRate(sampleRate, r)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		return s, nil
	case ".mp3":
		s, err := mp3.DecodeWithSampleRate(sampleRate, r)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		return s, nil
	}
	return nil, fmt.Errorf("%s: formato não suportado (use .wav, .ogg ou .mp3)", file)
}

// decodeAll decodifica o arquivo inteiro para PCM (usado nos efeitos).
func decodeAll(file string) ([]byte, error) {
	data, err := readSound(file)
	if err != nil {
		return nil, err
	}
	s, err := decode(file, data)
	if err != nil {
		return nil, err
	}
	return io.ReadAll(s)
}

func volumeOr1(v *float64) float64 {
	if v == nil {
		return 1
	}
	return *v
}
