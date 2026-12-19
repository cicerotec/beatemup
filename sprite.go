package main

// ─── Como funciona um spritesheet ──────────────────────────────────────────
//
// Um spritesheet é UMA imagem com todos os quadros (frames) de um personagem,
// organizados numa grade. Aqui usamos a convenção mais comum:
//
//	cada LINHA   = uma animação   (linha 0 = idle, linha 1 = walk, ...)
//	cada COLUNA  = um quadro dela (coluna 0 = primeiro quadro, ...)
//
//	   col 0   col 1   col 2   col 3
//	  ┌───────┬───────┬───────┬───────┐
//	0 │ idle0 │ idle1 │ idle2 │ idle3 │
//	  ├───────┼───────┼───────┼───────┤
//	1 │ walk0 │ walk1 │ walk2 │ ...   │
//	  └───────┴───────┴───────┴───────┘
//
// Todo quadro tem o mesmo tamanho (frameWidth x frameHeight) e um ÂNCORA:
// o pixel que fica "nos pés" do personagem. O jogo posiciona a âncora em
// (X, Y-Z) do lutador, então o desenho pode crescer para qualquer lado
// (um soco esticado, um chute alto) sem o personagem "pular" na tela.
//
// Os sprites são desenhados sempre olhando para a DIREITA. Para a esquerda
// o jogo espelha a imagem na hora de desenhar.
//
// Quais quadros mostrar é descrito no character.json. Existem dois tipos de
// animação:
//   - por TEMPO (idle, walk, hurt, getup): usam frameTime (em ticks; 60/s).
//   - por ESTADO do jogo (golpes, jump, knockdown): o quadro é escolhido pela
//     lógica — ex.: um golpe mostra o quadro 0 na preparação, 1 nos frames
//     ativos e 2 na recuperação. Assim a arte nunca "mente" sobre o hitbox.

import (
	"image"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/colorm"
)

// Animation é uma linha do spritesheet.
type Animation struct {
	Row       int  `json:"row"`       // linha da grade
	Frames    int  `json:"frames"`    // quantos quadros (colunas) usa
	FrameTime int  `json:"frameTime"` // ticks por quadro (0 = escolhido pela lógica)
	Loop      bool `json:"loop"`      // volta ao início quando acaba?
}

// frameAt converte "ticks desde o início" no índice do quadro.
func (a *Animation) frameAt(t int) int {
	if a.FrameTime <= 0 || a.Frames <= 1 {
		return 0
	}
	i := t / a.FrameTime
	if a.Loop {
		return i % a.Frames
	}
	return min(i, a.Frames-1)
}

// SpriteDef é o bloco "sprite" do character.json.
type SpriteDef struct {
	Image      string                `json:"image"`
	FrameW     int                   `json:"frameWidth"`
	FrameH     int                   `json:"frameHeight"`
	AnchorX    int                   `json:"anchorX"`
	AnchorY    int                   `json:"anchorY"`
	Animations map[string]*Animation `json:"animations"`
}

type SpriteSheet struct {
	SpriteDef
	img *ebiten.Image
}

// frame recorta o quadro i da animação (SubImage não copia pixels: é só uma "janela").
func (s *SpriteSheet) frame(name string, i int) *ebiten.Image {
	a := s.Animations[name]
	if a == nil {
		a, i = s.Animations["idle"], 0
	}
	i = max(0, min(i, a.Frames-1))
	x, y := i*s.FrameW, a.Row*s.FrameH
	return s.img.SubImage(image.Rect(x, y, x+s.FrameW, y+s.FrameH)).(*ebiten.Image)
}

type SpriteOpts struct {
	Scale float64 // 0 = 1x
	Flash bool    // pinta tudo de branco (impacto)
	Dim   bool    // escurece (personagem não selecionado)
}

// Draw desenha o quadro com a âncora em (x, y), espelhando se facing < 0.
func (s *SpriteSheet) Draw(dst *ebiten.Image, name string, i int, x, y, facing float64, o SpriteOpts) {
	sc := o.Scale
	if sc == 0 {
		sc = 1
	}
	var op colorm.DrawImageOptions
	// A ordem das transformações importa:
	op.GeoM.Translate(-float64(s.AnchorX), -float64(s.AnchorY)) // 1) âncora vai para (0,0)
	if facing < 0 {
		op.GeoM.Scale(-1, 1) // 2) espelha em volta da âncora
	}
	op.GeoM.Scale(sc, sc)                           // 3) amplia
	op.GeoM.Translate(math.Floor(x), math.Floor(y)) // 4) leva para a posição no mundo (pixel inteiro = sem borrão)

	var cm colorm.ColorM
	switch {
	case o.Flash:
		cm.Scale(0, 0, 0, 1)     // zera a cor, mantém a transparência...
		cm.Translate(1, 1, 1, 0) // ...e soma branco
	case o.Dim:
		cm.Scale(0.4, 0.4, 0.5, 1)
	}
	colorm.DrawImage(dst, s.frame(name, i), cm, &op)
}

// frameFor decide qual animação/quadro mostrar para o estado atual do lutador.
func (s *SpriteSheet) frameFor(f *Fighter) (string, int) {
	timed := func(name string) (string, int) {
		if a := s.Animations[name]; a != nil {
			return name, a.frameAt(f.Timer)
		}
		return name, 0
	}
	attack := func() (string, int) {
		// Primeiro quadro = preparação, último = recuperação, e os do meio se
		// repartem pelos frames ativos (1 num soco, vários num giro).
		last := 2
		if a := s.Animations[f.Atk.Anim]; a != nil {
			last = max(last, a.Frames-1)
		}
		switch t := f.AtkTimer - f.Atk.Startup; {
		case t < 0:
			return f.Atk.Anim, 0
		case t < f.Atk.Active:
			return f.Atk.Anim, 1 + t*(last-1)/f.Atk.Active
		default:
			return f.Atk.Anim, last
		}
	}
	// up/down: 0 subindo, 1 caindo.
	upDown := func(name string) (string, int) {
		if f.VZ > 0 {
			return name, 0
		}
		return name, 1
	}

	switch f.State {
	case StWalk:
		return timed("walk")
	case StAttack:
		if f.Atk != nil {
			return attack()
		}
	case StJump:
		if f.Atk != nil {
			return attack()
		}
		return upDown("jump")
	case StHurt:
		return timed("hurt")
	case StKnockdown:
		return upDown("knockdown")
	case StDown, StDead:
		return "down", 0
	case StGetup:
		return timed("getup")
	}
	return timed("idle")
}
