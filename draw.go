package main

import (
	"fmt"
	"image/color"
	"math"
	"math/rand"
	"sort"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

func rect(dst *ebiten.Image, x, y, w, h float64, c color.Color) {
	vector.DrawFilledRect(dst, float32(x), float32(y), float32(w), float32(h), c, false)
}

// shade clareia (k > 1) ou escurece (k < 1) uma cor.
func shade(c color.RGBA, k float64) color.RGBA {
	m := func(v uint8) uint8 { return uint8(math.Min(255, float64(v)*k)) }
	return color.RGBA{m(c.R), m(c.G), m(c.B), c.A}
}

func (g *Game) Draw(screen *ebiten.Image) {
	if g.scene == sceneSelect {
		g.drawSelect(screen)
		return
	}
	// Tremida de tela: desloca todo o "mundo".
	var sx, sy float64
	if g.shake > 0 {
		sx, sy = float64(rand.Intn(5)-2), float64(rand.Intn(5)-2)
	}
	ox := -g.camX + sx

	g.drawBackground(screen, ox, sy)

	// Ordena pela profundidade (Y): quem está mais "embaixo" é desenhado por cima.
	type drawable struct {
		f     *Fighter
		enemy *Enemy
	}
	list := []drawable{{f: g.player.Fighter}}
	for _, e := range g.enemies {
		list = append(list, drawable{e.Fighter, e})
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].f.Y < list[j].f.Y })
	for _, d := range list {
		drawFighter(screen, d.f, d.enemy, ox, sy)
	}

	g.drawHUD(screen)
}

func (g *Game) drawBackground(dst *ebiten.Image, ox, oy float64) {
	const sidewalk = 152.0 // onde os prédios encostam na calçada
	dst.Fill(color.RGBA{36, 28, 58, 255})

	// Prédios ao fundo com parallax (andam mais devagar que a rua).
	par := ox * 0.5
	for i := 0; i < 50; i++ {
		bx := float64(i)*120 + par
		if bx < -130 || bx > screenW {
			continue
		}
		h := 95 + float64((i*37)%60)
		top := sidewalk - h + oy
		c := color.RGBA{uint8(50 + (i*13)%30), uint8(45 + (i*7)%20), 80, 255}
		rect(dst, bx, top, 108, h, c)
		rect(dst, bx, top, 108, 4, shade(c, 1.25)) // beiral
		for wy := top + 12; wy < sidewalk-24+oy; wy += 22 {
			for wx := bx + 9; wx < bx+96; wx += 18 {
				if (int(wx)+int(wy)+i)%3 != 0 {
					rect(dst, wx, wy, 9, 12, color.RGBA{230, 200, 90, 255})
					rect(dst, wx, wy+9, 9, 3, color.RGBA{190, 150, 70, 255})
				}
			}
		}
	}

	// Calçada, meio-fio e rua.
	rect(dst, 0, sidewalk+oy, screenW, 18, color.RGBA{120, 115, 125, 255})
	start := math.Mod(ox, 40)
	for x := start - 40; x < screenW; x += 40 { // juntas da calçada
		rect(dst, x, sidewalk+oy, 1, 18, color.RGBA{100, 96, 108, 255})
	}
	rect(dst, 0, sidewalk+18+oy, screenW, 5, color.RGBA{90, 85, 95, 255})
	rect(dst, 0, streetTop+oy, screenW, screenH-streetTop, color.RGBA{64, 62, 74, 255})
	start = math.Mod(ox, 96)
	for x := start - 96; x < screenW; x += 96 { // faixa central
		rect(dst, x, 218+oy, 46, 4, color.RGBA{200, 190, 120, 255})
	}
	// Placa de "fim de fase".
	endX := levelWidth - 60 + ox
	rect(dst, endX, 80+oy, 6, 95, color.RGBA{180, 180, 180, 255})
	rect(dst, endX-22, 74+oy, 50, 22, color.RGBA{40, 160, 70, 255})
}

func drawFighter(dst *ebiten.Image, f *Fighter, e *Enemy, ox, oy float64) {
	x := f.X + ox
	ground := f.Y + oy

	// Sombra no chão (fica no Y mesmo quando pula: é isso que vende a profundidade).
	sh := color.RGBA{0, 0, 0, 90}
	rect(dst, x-f.W/2+3, ground-3, f.W-6, 6, sh) // "elipse" com dois retângulos
	rect(dst, x-f.W/2, ground-2, f.W, 4, sh)

	if f.State == StDead && (f.Timer/4)%2 == 0 {
		return
	}
	if f.Invuln > 0 && (f.Invuln/3)%2 == 0 {
		return
	}

	feet := ground - f.Z

	// Escolhe o quadro do spritesheet pelo estado do lutador e desenha.
	name, i := f.Sheet.frameFor(f)
	drawTrail(dst, f, x, feet, false)
	f.Sheet.Draw(dst, name, i, x, feet, f.Facing, SpriteOpts{Flash: f.Flash > 0})
	drawTrail(dst, f, x, feet, true)

	// Aviso de ataque do inimigo: dá tempo do jogador reagir.
	if e != nil && e.telegraphing() {
		ebitenutil.DebugPrintAt(dst, "!", int(x)-3, int(feet-f.H)-18)
	}
}

// drawTrail desenha o rastro do especial: um arco que gira em volta do lutador.
// Metade passa por trás do sprite e metade pela frente, e é isso que dá a volta.
func drawTrail(dst *ebiten.Image, f *Fighter, x, feet float64, front bool) {
	if !f.isActive() || f.Atk.Trail == 0 {
		return
	}
	const turns, length = 2.0, 26
	head := float64(f.AtkTimer-f.Atk.Startup) / float64(f.Atk.Active) * turns * 2 * math.Pi
	for i := range length {
		a := head - float64(i)*0.1
		if (math.Sin(a) > 0) != front {
			continue
		}
		fade := 1 - float64(i)/length
		size := 1 + 3*fade
		px := x + f.Facing*math.Cos(a)*f.Atk.Reach
		py := feet - f.Atk.Trail + math.Sin(a)*f.Atk.Reach*0.2
		v := uint8(220 * fade) // cor pré-multiplicada pela transparência
		rect(dst, math.Floor(px-size/2), math.Floor(py-size/2), math.Ceil(size), math.Ceil(size), color.RGBA{v, v, uint8(float64(v) * 0.85), v})
	}
}

func bar(dst *ebiten.Image, x, y, w float64, hp, max int, c color.RGBA) {
	rect(dst, x-1, y-1, w+2, 10, color.RGBA{0, 0, 0, 255})
	rect(dst, x, y, w, 8, color.RGBA{140, 30, 30, 255})
	rect(dst, x, y, w*float64(hp)/float64(max), 8, c)
	rect(dst, x, y, w*float64(hp)/float64(max), 2, shade(c, 1.2)) // brilho
}

func (g *Game) drawHUD(dst *ebiten.Image) {
	p := g.player
	drawMuted(dst, g.audio)
	ebitenutil.DebugPrintAt(dst, p.Name, 8, 2)
	bar(dst, 8, 18, 160, p.HP, p.MaxHP, color.RGBA{250, 210, 40, 255})
	ebitenutil.DebugPrintAt(dst, fmt.Sprintf("SCORE %06d", g.score), screenW-80, 2)

	if e := g.lastHit; e != nil && !e.Removed {
		ebitenutil.DebugPrintAt(dst, e.Name, 8, 30)
		bar(dst, 8, 46, 110, e.HP, e.MaxHP, color.RGBA{250, 140, 40, 255})
	}

	blink := (g.frame/20)%2 == 0
	switch {
	case p.State == StDead:
		printCenter(dst, "GAME OVER", screenW/2, 100)
		printCenter(dst, "ENTER para continuar", screenW/2, 118)
	case g.waveIdx >= len(waves):
		printCenter(dst, "STAGE CLEAR!", screenW/2, 100)
	case !g.waveActive && blink:
		ebitenutil.DebugPrintAt(dst, "GO! -->", screenW-60, 100)
	}

	if g.frame < 60*8 {
		printCenter(dst, "Setas:mover Z:soco X:pulo Z+X:giratoria R:reinicia M:som Esc:sai", screenW/2, 252)
	}
}

// drawMuted mostra um aviso no canto quando o som está desligado (tecla M).
func drawMuted(dst *ebiten.Image, a *Audio) {
	if a.Muted() {
		ebitenutil.DebugPrintAt(dst, "MUDO", screenW-28, 16)
	}
}
