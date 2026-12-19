package main

import (
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
)

func (g *Game) updateSelect() {
	n := len(g.chars)
	if keyJust(ebiten.KeyArrowLeft, ebiten.KeyA) {
		g.sel = (g.sel + n - 1) % n
		g.audio.Play(SfxCursor)
	}
	if keyJust(ebiten.KeyArrowRight, ebiten.KeyD) {
		g.sel = (g.sel + 1) % n
		g.audio.Play(SfxCursor)
	}
	if keyJust(ebiten.KeyZ, ebiten.KeyJ, ebiten.KeyEnter) {
		g.audio.Play(SfxConfirm)
		g.startStage()
	}
}

// printCenter: a fonte de debug tem 6px por letra (e não tem acentos).
func printCenter(dst *ebiten.Image, s string, cx, y int) {
	ebitenutil.DebugPrintAt(dst, s, cx-len(s)*3, y)
}

func (g *Game) drawSelect(dst *ebiten.Image) {
	dst.Fill(color.RGBA{20, 16, 36, 255})
	printCenter(dst, "ESCOLHA SEU LUTADOR", screenW/2, 10)

	n := len(g.chars)
	const feetY = 150.0
	for i, c := range g.chars {
		cx := screenW * (2*i + 1) / (2 * n)
		selected := i == g.sel

		plat := color.RGBA{60, 52, 90, 255}
		if selected {
			plat = color.RGBA{250, 210, 40, 255}
		}
		rect(dst, float64(cx-40), feetY-3, 80, 6, plat)

		idle := c.Sheet.Animations["idle"]
		c.Sheet.Draw(dst, "idle", idle.frameAt(g.frame), float64(cx), feetY, 1,
			SpriteOpts{Dim: !selected})

		printCenter(dst, c.Name, cx, 160)
		statRow(dst, "FORCA", c.Rating.Power, cx, 180)
		statRow(dst, "VELOC", c.Rating.Speed, cx, 192)
		statRow(dst, "VIDA ", c.Rating.Health, cx, 204)
	}

	printCenter(dst, g.chars[g.sel].Description, screenW/2, 228)
	printCenter(dst, "<- -> escolher  Z confirmar  M som  Esc sair", screenW/2, 250)
	drawMuted(dst, g.audio)
}

func statRow(dst *ebiten.Image, label string, v, cx, y int) {
	x := cx - 32
	ebitenutil.DebugPrintAt(dst, label, x, y)
	for k := 0; k < 5; k++ {
		c := color.RGBA{70, 62, 96, 255}
		if k < v {
			c = color.RGBA{250, 210, 40, 255}
		}
		rect(dst, float64(x+34+k*6), float64(y+5), 5, 6, c)
	}
}
