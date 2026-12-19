package main

// ─── Importar arte pronta ───────────────────────────────────────────────────
//
// Se existe art/<id>.png, o sheet do personagem é montado a partir dela em vez
// de ser desenhado por código. A arte precisa ter:
//
//   - fundo transparente;
//   - uma linha por animação, na ordem dos "row" do JSON;
//   - em cada linha, o mesmo número de quadros do JSON, separados por espaço vazio.
//
// Os quadros não precisam estar numa grade certinha: o importador acha cada um
// pelos espaços vazios, reduz para o tamanho do jogo e alinha pela âncora.

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

// importCfg diz como encaixar a arte de um personagem no jogo.
type importCfg struct {
	height float64           // altura, em pixels do jogo, do primeiro quadro de "idle"
	wide   float64           // largura do corpo (0 ou 1 = igual à arte)
	align  map[string]string // animação -> alinhamento horizontal (padrão: "feet")
	remix  map[string][]shot // animações montadas com quadros de outras linhas da arte
	spin   *spinCfg          // como montar a animação "special" (giro)
	from   *variant          // se preenchido, a arte é derivada da de outro personagem
}

// shot é um quadro emprestado de outra animação, girado em volta dos pés.
type shot struct {
	anim  string
	frame int
	deg   float64 // inclinação; negativo = para trás
}

// spinCfg monta um giro com poses de perfil: estreitar, espelhar e alargar de
// novo a mesma pose engana o olho e parece uma volta completa.
type spinCfg struct {
	start, end shot
	swing      []shot // poses do giro, usadas em rodízio
	arms       bool   // abre os dois braços: repete atrás o braço esticado, espelhado
}

// Largura do corpo em cada quadro do giro (negativo = virado para o outro lado).
var spinTurn = []float64{1, 0.7, -0.7, -1, -0.7, 0.7}

// Faixa do corpo onde fica o braço esticado (0 = topo da cabeça, 1 = pés).
const armTop, armBottom = 0.27, 0.46

// Rasteira: agacha, apoia a mão no chão e varre com as pernas.
var sweep = &spinCfg{
	start: shot{"getup", 0, 0}, end: shot{"getup", 1, 0},
	swing: []shot{{"hurt", 0, -14}},
}

// Alinhamentos:
//
//	feet    meio dos dois pés (golpes no chão: os pés ficam plantados)
//	head    pela cabeça (andar e pular: as pernas mexem, o corpo não treme)
//	center  meio do desenho (caído no chão)
var alignDefault = map[string]string{
	"walk": "head", "jump": "head", "jumpkick": "head",
	"knockdown": "center", "down": "center", "getup": "center", "hurt": "center",
}

// Na arte do Dante, a linha "hurt" já mostra ele caindo no chão. Para um soco
// leve fica exagerado, então usamos a pose de guarda inclinada para trás.
var hurtLean = []shot{{"idle", 0, -13}, {"idle", 0, -7}}

var imports = map[string]importCfg{
	"dante": {
		height: 85,
		align:  alignDefault,
		remix: map[string][]shot{
			"hurt": hurtLean,
			// No último quadro da arte o punho encosta no rosto e sumiria com a
			// cabeça antiga: o gancho termina voltando para a pose inicial.
			"finisher": {{"finisher", 0, 0}, {"finisher", 1, 0}, {"finisher", 0, 0}},
		},
		spin: sweep,
		// Só troca a cabeça: sem rampas de cor, o corpo fica como na arte.
		from: &variant{base: "dante", head: "dante_head.png", headX: 51.5, headY: 27, headScale: 0.9},
	},
	"nina": {
		height: 81, wide: 0.92,
		align: alignDefault,
		remix: map[string][]shot{
			"hurt":     hurtLean,
			"finisher": {{"jumpkick", 0, -4}, {"jumpkick", 1, -24}, {"jumpkick", 2, -8}}, // chute alto
		},
		spin: sweep,
		from: &variant{
			base: "dante", head: "nina_head.png", headX: 51.5, headY: 27, headScale: 0.92,
			skin:   tones(0x3c1c1a, 0x784230, 0xb26c4c, 0xd6946c, 0xf2c096),
			jacket: tones(0x22102e, 0x4a1f63, 0x7a35a0, 0xa95ccb, 0xd79af0),
			shirt:  tones(0x4a4658, 0x8f8aa0, 0xcfcbdc, 0xf4f2fa),
			pants:  tones(0x14141c, 0x2a2a38, 0x454459, 0x66657e, 0x9493ad),
			boots:  tones(0x3a3a48, 0x77778a, 0xb4b4c4, 0xe6e6f0),
		},
	},
	"tito": {
		height: 95, wide: 1.18,
		align: alignDefault,
		remix: map[string][]shot{
			"hurt":     hurtLean,
			"finisher": {{"finisher", 1, -6}, {"cross", 1, 12}, {"cross", 2, 6}}, // marretada: braço no alto e desce
		},
		// Grande demais para rasteira: gira em pé, de braços abertos.
		spin: &spinCfg{
			start: shot{"jab", 0, -6}, end: shot{"jab", 0, 0},
			swing: []shot{{"jab", 1, 0}}, arms: true,
		},
		from: &variant{
			base: "dante", head: "tito_head.png", headX: 51.5, headY: 27, headScale: 0.88,
			skin:   tones(0x2c1612, 0x54301f, 0x7c4a33, 0xa4694a, 0xce966e),
			jacket: tones(0x10200f, 0x24452a, 0x3b6b3f, 0x5f9558, 0x97c485),
			shirt:  tones(0x16161a, 0x2c2c33, 0x4a4a54, 0x74747f),
			pants:  tones(0x1c1a18, 0x3d3830, 0x665d4d, 0x918569, 0xbcb08e),
			boots:  tones(0x0e0c0c, 0x2a2626, 0x4a4444, 0x75706e),
		},
	},

	// ── Inimigos ──
	"punk": {
		height: 82, wide: 0.95,
		align: alignDefault,
		remix: map[string][]shot{
			"hurt":   hurtLean,
			"attack": {{"jab", 0, -9}, {"jab", 1, 3}, {"jab", 2, 0}}, // recua o corpo antes do soco: dá tempo de reagir
		},
		from: &variant{
			base: "dante", head: "punk_head.png", headX: 51.5, headY: 27, headScale: 0.9,
			skin:   tones(0x4a2420, 0x8c5244, 0xc88a70, 0xe8b494, 0xfad8bc),
			jacket: tones(0x101016, 0x24242e, 0x3c3c4a, 0x62627a, 0x9c9cb8),
			shirt:  tones(0x4c4a4c, 0x8e8a88, 0xcac6c0, 0xf0ede6),
			pants:  tones(0x2c0a10, 0x5e1620, 0x982634, 0xc84450, 0xee7c7c),
			boots:  tones(0x0c0a0e, 0x242028, 0x423c48, 0x706878),
		},
	},
	"brute": {
		height: 98, wide: 1.3,
		align: alignDefault,
		remix: map[string][]shot{
			"hurt":   hurtLean,
			"attack": {{"finisher", 1, -10}, {"cross", 1, 13}, {"cross", 2, 6}}, // punho no alto, depois desce com o corpo
		},
		from: &variant{
			base: "dante", head: "brute_head.png", headX: 51.5, headY: 27, headScale: 0.86,
			skin:   tones(0x3e1e16, 0x78442f, 0xb07250, 0xd69c74, 0xf2c8a2),
			jacket: tones(0x2e1a08, 0x66400f, 0xa46d18, 0xd69c34, 0xf6d072),
			shirt:  tones(0x3c3834, 0x78726a, 0xb4aca0, 0xe4dccc),
			pants:  tones(0x14161c, 0x2a2e3a, 0x464c5c, 0x6a7286, 0x98a0b4),
			boots:  tones(0x1a100a, 0x3e281a, 0x64452e, 0x926c4c),
		},
	},
}

// importSheet monta o sheet de cf. layout é o JSON que descreve as linhas da
// arte: o do próprio personagem ou, se ele é derivado, o do personagem de origem.
func importSheet(path string, cf, layout charFile, cfg importCfg) (*image.RGBA, error) {
	if cfg.from != nil {
		path = filepath.Join(filepath.Dir(path), cfg.from.base+".png")
	}
	src, err := loadNRGBA(path)
	if err != nil {
		return nil, err
	}
	s := cf.Sprite
	rows := findRows(src)
	cells := map[string][]image.Rectangle{}
	for name, a := range layout.Sprite.Animations {
		if a.Row >= len(rows) {
			continue // não está na arte: precisa ser montada (remix ou spin)
		}
		if len(rows[a.Row]) != a.Frames {
			return nil, fmt.Errorf("%s: %q (linha %d) tem %d quadros na arte e %d no JSON", path, name, a.Row, len(rows[a.Row]), a.Frames)
		}
		cells[name] = rows[a.Row]
	}
	if len(cells["idle"]) == 0 {
		return nil, fmt.Errorf("%s: falta a animação idle", path)
	}
	idle := cells["idle"][0]
	scale := cfg.height / float64(idle.Dy())
	wide := cfg.wide
	if wide == 0 {
		wide = 1
	}
	// Deitado, a "largura" do corpo é vertical.
	stretch := func(anim string) (x, y float64) {
		if anim == "knockdown" || anim == "down" {
			return 1, wide
		}
		return wide, 1
	}
	art := src
	if v := cfg.from; v != nil {
		head, err := loadNRGBA(filepath.Join(filepath.Dir(path), v.head))
		if err != nil {
			return nil, err
		}
		art = buildVariant(src, head, *v, cells, func(anim string) (float64, float64) {
			x, y := stretch(anim)
			return 1 / x, 1 / y
		})
	}
	// Distância entre a cabeça e o meio dos pés na pose parada.
	headOff := headX(src, idle) - feetX(src, idle)

	cols, nRows := 0, 0
	for _, a := range s.Animations {
		cols, nRows = max(cols, a.Frames), max(nRows, a.Row+1)
	}
	sheet := image.NewRGBA(image.Rect(0, 0, cols*s.FrameW, nRows*s.FrameH))
	for name, a := range s.Animations {
		for i := 0; i < a.Frames; i++ {
			from := shot{name, i, 0}
			if m := cfg.remix[name]; len(m) > 0 {
				from = m[min(i, len(m)-1)]
			}
			turn, arms := 1.0, false
			if c := cfg.spin; c != nil && name == "special" {
				switch k := i - 1; {
				case i == 0:
					from = c.start
				case i == a.Frames-1:
					from = c.end
				default:
					from, turn, arms = c.swing[k%len(c.swing)], spinTurn[k%len(spinTurn)], c.arms
				}
			}
			if from.frame >= len(cells[from.anim]) {
				return nil, fmt.Errorf("%s: %q quadro %d usa %q[%d], que não existe na arte", path, name, i, from.anim, from.frame)
			}
			cell, mode := cells[from.anim][from.frame], cfg.align[from.anim]
			var px float64
			switch mode {
			case "head":
				px = headX(src, cell) - headOff
			case "center":
				px = float64(cell.Min.X+cell.Max.X) / 2
			default:
				px = feetX(src, cell)
			}
			// As medidas vêm da arte original (src); os pixels, da versão pintada (art).
			sx, sy := stretch(from.anim)
			area := cell
			if cfg.from != nil {
				area = cell.Inset(-14) // folga: a cabeça trocada pode passar do quadro original
			}
			frame, cut := resample(art, area, px, float64(cell.Max.Y), scale*sx*turn, scale*sy, math.Copysign(1, turn)*from.deg*math.Pi/180, s.FrameW, s.FrameH, s.AnchorX, s.AnchorY)
			if arms {
				band := image.Rect(area.Min.X, cell.Min.Y+int(armTop*float64(cell.Dy())), area.Max.X, cell.Min.Y+int(armBottom*float64(cell.Dy())))
				back, backCut := resample(art, band, px, float64(cell.Max.Y), -scale*sx*turn, scale*sy, 0, s.FrameW, s.FrameH, s.AnchorX, s.AnchorY)
				draw.Draw(back, back.Bounds(), frame, image.Point{}, draw.Over)
				frame, cut = back, cut || backCut
			}
			if cut {
				return nil, fmt.Errorf("%s: %q quadro %d não cabe em %dx%d", path, name, i, s.FrameW, s.FrameH)
			}
			r := image.Rect(i*s.FrameW, a.Row*s.FrameH, (i+1)*s.FrameW, (a.Row+1)*s.FrameH)
			draw.Draw(sheet, r, frame, image.Point{}, draw.Src)
		}
	}
	return sheet, nil
}

// resample reduz (e gira) um quadro, pondo o ponto (px, py) da arte na âncora.
// Cada pixel do jogo é a média de 5x5 amostras; a borda fica dura (sem
// semitransparência), como em pixel art. cut avisa se o desenho tocou a borda.
func resample(src *image.NRGBA, area image.Rectangle, px, py, sx, sy, ang float64, w, h, ax, ay int) (out *image.RGBA, cut bool) {
	const n = 5
	out = image.NewRGBA(image.Rect(0, 0, w, h))
	sin, cos := math.Sincos(-ang)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var r, g, b, hits int
			for k := 0; k < n*n; k++ {
				dx := float64(x-ax) + (float64(k%n)+0.5)/n
				dy := float64(y-ay) + (float64(k/n)+0.5)/n
				p := image.Pt(int(math.Floor(px+(dx*cos-dy*sin)/sx)), int(math.Floor(py+(dx*sin+dy*cos)/sy)))
				if !p.In(area) || !solid(src, p.X, p.Y) {
					continue
				}
				c := src.NRGBAAt(p.X, p.Y)
				r, g, b, hits = r+int(c.R), g+int(c.G), b+int(c.B), hits+1
			}
			if hits*2 < n*n {
				continue
			}
			out.SetRGBA(x, y, color.RGBA{uint8(r / hits), uint8(g / hits), uint8(b / hits), 255})
			cut = cut || x == 0 || y == 0 || x == w-1 || y == h-1
		}
	}
	return out, cut
}

func solid(m *image.NRGBA, x, y int) bool { return m.NRGBAAt(x, y).A >= 128 }

// findRows acha as linhas e, em cada uma, o retângulo justo de cada quadro.
func findRows(m *image.NRGBA) [][]image.Rectangle {
	b := m.Bounds()
	var rows [][]image.Rectangle
	for _, yr := range spans(b.Min.Y, b.Max.Y, 5, func(y int) int { return countRow(m, y, b.Min.X, b.Max.X) }) {
		var row []image.Rectangle
		for _, xr := range spans(b.Min.X, b.Max.X, 12, func(x int) int { return countCol(m, x, yr[0], yr[1]) }) {
			// O quadro pode ser mais baixo que a linha: ajusta topo e pés.
			t := spans(yr[0], yr[1], yr[1]-yr[0], func(y int) int { return countRow(m, y, xr[0], xr[1]) })
			if len(t) > 0 {
				row = append(row, image.Rect(xr[0], t[0][0], xr[1], t[0][1]))
			}
		}
		rows = append(rows, row)
	}
	return rows
}

// spans devolve os trechos [início, fim) com desenho, juntando vãos de até gap.
// Trechos com menos de 10 pixels de comprimento são sujeira e saem.
func spans(from, to, gap int, count func(int) int) [][2]int {
	var out [][2]int
	for i := from; i < to; i++ {
		if count(i) < 2 {
			continue
		}
		if n := len(out); n > 0 && i-out[n-1][1] <= gap {
			out[n-1][1] = i + 1
		} else {
			out = append(out, [2]int{i, i + 1})
		}
	}
	keep := out[:0]
	for _, s := range out {
		if s[1]-s[0] >= 10 {
			keep = append(keep, s)
		}
	}
	return keep
}

func countRow(m *image.NRGBA, y, x0, x1 int) (n int) {
	for x := x0; x < x1; x++ {
		if solid(m, x, y) {
			n++
		}
	}
	return n
}

func countCol(m *image.NRGBA, x, y0, y1 int) (n int) {
	for y := y0; y < y1; y++ {
		if solid(m, x, y) {
			n++
		}
	}
	return n
}

// headX: centro dos pixels no quinto de cima do quadro.
func headX(m *image.NRGBA, c image.Rectangle) float64 {
	sum, n := 0, 0
	for y := c.Min.Y; y < c.Min.Y+c.Dy()/5; y++ {
		for x := c.Min.X; x < c.Max.X; x++ {
			if solid(m, x, y) {
				sum, n = sum+x, n+1
			}
		}
	}
	return float64(sum)/float64(max(n, 1)) + 0.5
}

// feetX: meio entre as pontas dos pés (o oitavo de baixo do quadro).
func feetX(m *image.NRGBA, c image.Rectangle) float64 {
	lo, hi := c.Max.X, c.Min.X
	for y := c.Max.Y - c.Dy()/8; y < c.Max.Y; y++ {
		for x := c.Min.X; x < c.Max.X; x++ {
			if solid(m, x, y) {
				lo, hi = min(lo, x), max(hi, x+1)
			}
		}
	}
	return float64(lo+hi) / 2
}

func loadNRGBA(path string) (*image.NRGBA, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	out := image.NewNRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	return out, nil
}
