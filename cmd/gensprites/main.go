// Command gensprites desenha spritesheets PROVISÓRIOS para personagens e inimigos.
//
// Ele lê o layout (linhas/quadros) de assets/characters/<id>/character.json
// e assets/enemies/<id>/enemy.json e pinta um boneco pixel-art em cada quadro, a partir de um "esqueleto"
// (cabeça, tronco, braços e pernas) posicionado em poses diferentes.
//
// A ideia é ter algo que funciona JÁ, para você abrir o PNG num editor
// (Aseprite, LibreSprite, Piskel, GIMP...) e repintar por cima, quadro a quadro.
//
//	go run ./cmd/gensprites              # gera só os PNGs que ainda não existem
//	go run ./cmd/gensprites -only punk   # só um personagem/inimigo
//	go run ./cmd/gensprites -force       # SOBRESCREVE (apaga sua arte!)
//	go run ./cmd/gensprites -grid        # também salva sheet_grid.png com a grade e a âncora
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
)

// ─── Visual de cada personagem ───────────────────────────────────────────────

type look struct {
	scale                     float64 // tamanho do esqueleto (1 = ~43px de altura)
	headR, armR, legR, torsoR float64 // espessuras em pixels
	skin, hair, shirt, pants  color.RGBA
	shoes, accent             color.RGBA
	hairStyle                 string // bandana | ponytail | bald | mohawk | buzz
	sleeves                   bool   // camiseta com manga?
	finisher                  string // uppercut | kick | hammer (pose do 3º golpe)
	attackAs                  string // inimigos: qual pose usar na animação "attack" (ex.: jab, finisher)
}

var looks = map[string]look{
	"dante": {
		scale: 1.0, headR: 5, armR: 2, legR: 2.5, torsoR: 5,
		skin: rgb(232, 180, 140), hair: rgb(60, 40, 30), shirt: rgb(236, 236, 236),
		pants: rgb(50, 80, 150), shoes: rgb(45, 40, 40), accent: rgb(210, 40, 40),
		hairStyle: "bandana", sleeves: true, finisher: "uppercut",
	},
	"nina": {
		scale: 0.93, headR: 4.5, armR: 1.6, legR: 2, torsoR: 4,
		skin: rgb(200, 140, 100), hair: rgb(35, 22, 45), shirt: rgb(150, 60, 190),
		pants: rgb(40, 35, 52), shoes: rgb(235, 235, 235), accent: rgb(250, 200, 60),
		hairStyle: "ponytail", sleeves: false, finisher: "kick",
	},
	"tito": {
		scale: 1.12, headR: 5.5, armR: 3.2, legR: 3.4, torsoR: 8,
		skin: rgb(180, 120, 90), hair: rgb(70, 45, 30), shirt: rgb(60, 140, 80),
		pants: rgb(58, 58, 92), shoes: rgb(30, 30, 30), accent: rgb(200, 160, 40),
		hairStyle: "bald", sleeves: false, finisher: "hammer",
	},

	// Inimigos
	"punk": {
		scale: 0.9, headR: 4.5, armR: 1.8, legR: 2.2, torsoR: 4.5,
		skin: rgb(225, 175, 140), hair: rgb(60, 200, 90), shirt: rgb(45, 42, 52),
		pants: rgb(170, 40, 50), shoes: rgb(30, 28, 30), accent: rgb(200, 200, 210),
		hairStyle: "mohawk", sleeves: true, attackAs: "jab",
	},
	"brute": {
		scale: 1.12, headR: 5.5, armR: 3.4, legR: 3.5, torsoR: 8.5,
		skin: rgb(205, 150, 115), hair: rgb(40, 32, 30), shirt: rgb(120, 70, 170),
		pants: rgb(48, 44, 58), shoes: rgb(80, 55, 35), accent: rgb(220, 220, 220),
		hairStyle: "buzz", sleeves: false, finisher: "hammer", attackAs: "finisher",
	},
}

var (
	outlineCol = rgb(24, 18, 32)
	eyeCol     = rgb(25, 20, 30)
)

// ─── Leitura do character.json / enemy.json (só o bloco "sprite") ────────────

type charFile struct {
	Sprite struct {
		Image      string `json:"image"`
		FrameW     int    `json:"frameWidth"`
		FrameH     int    `json:"frameHeight"`
		AnchorX    int    `json:"anchorX"`
		AnchorY    int    `json:"anchorY"`
		Animations map[string]struct {
			Row    int `json:"row"`
			Frames int `json:"frames"`
		} `json:"animations"`
	} `json:"sprite"`
}

func main() {
	root := flag.String("dir", "assets", "pasta de assets")
	force := flag.Bool("force", false, "sobrescreve PNGs existentes (CUIDADO: apaga sua arte)")
	only := flag.String("only", "", "gera só este personagem/inimigo (ex.: dante, punk)")
	grid := flag.Bool("grid", false, "salva também <nome>_grid.png com a grade e a âncora desenhadas")
	flag.Parse()

	// pasta -> nome do JSON dentro de cada subpasta
	kinds := []struct{ dir, file string }{
		{"characters", "character.json"},
		{"enemies", "enemy.json"},
	}
	for _, k := range kinds {
		dir := filepath.Join(*root, k.dir)
		entries, err := os.ReadDir(dir)
		if err != nil {
			log.Fatalf("rode a partir da raiz do projeto: %v", err)
		}
		for _, e := range entries {
			if e.IsDir() && (*only == "" || e.Name() == *only) {
				generate(filepath.Join(dir, e.Name()), k.file, *force, *grid)
			}
		}
	}
}

func generate(dir, jsonFile string, force, grid bool) {
	id := filepath.Base(dir)
	lk, ok := looks[id]
	if !ok {
		log.Printf("%s: sem visual definido em looks (cmd/gensprites), pulando", id)
		return
	}
	var cf charFile
	data, err := os.ReadFile(filepath.Join(dir, jsonFile))
	if err == nil {
		err = json.Unmarshal(data, &cf)
	}
	if err != nil {
		log.Fatalf("%s: %v", id, err)
	}
	out := filepath.Join(dir, cf.Sprite.Image)
	if _, err := os.Stat(out); err == nil && !force {
		log.Printf("%s: %s já existe, mantendo (use -force para sobrescrever)", id, out)
		return
	}
	sheet := buildSheet(cf, lk)
	must(savePNG(out, sheet))
	log.Printf("%s: gerado %s (%dx%d)", id, out, sheet.Bounds().Dx(), sheet.Bounds().Dy())
	if grid {
		g := out[:len(out)-len(filepath.Ext(out))] + "_grid.png"
		must(savePNG(g, withGrid(sheet, cf)))
		log.Printf("%s: gerado %s", id, g)
	}
}

func buildSheet(cf charFile, lk look) *image.RGBA {
	s := cf.Sprite
	cols, rows := 0, 0
	names := make([]string, 0, len(s.Animations))
	for name, a := range s.Animations {
		cols, rows = max(cols, a.Frames), max(rows, a.Row+1)
		names = append(names, name)
	}
	sort.Strings(names)
	sheet := image.NewRGBA(image.Rect(0, 0, cols*s.FrameW, rows*s.FrameH))
	for _, name := range names {
		a := s.Animations[name]
		for i := 0; i < a.Frames; i++ {
			p, ok := makePose(name, i, a.Frames, lk)
			if !ok && i == 0 {
				log.Printf("  animação %q desconhecida pelo gerador: usando pose parada", name)
			}
			frame := image.NewRGBA(image.Rect(0, 0, s.FrameW, s.FrameH))
			render(frame, p, lk, float64(s.AnchorX), float64(s.AnchorY))
			outline(frame)
			r := image.Rect(i*s.FrameW, a.Row*s.FrameH, (i+1)*s.FrameW, (a.Row+1)*s.FrameH)
			draw.Draw(sheet, r, frame, image.Point{}, draw.Src)
		}
	}
	return sheet
}

// withGrid: cópia do sheet com as bordas dos quadros e a âncora marcadas (referência para desenhar).
func withGrid(src *image.RGBA, cf charFile) *image.RGBA {
	s := cf.Sprite
	b := src.Bounds()
	img := image.NewRGBA(b)
	draw.Draw(img, b, &image.Uniform{rgb(70, 70, 90)}, image.Point{}, draw.Src)
	draw.Draw(img, b, src, image.Point{}, draw.Over)
	line := rgb(120, 120, 150)
	for x := 0; x < b.Dx(); x += s.FrameW {
		for y := 0; y < b.Dy(); y++ {
			img.Set(x, y, line)
		}
	}
	for y := 0; y < b.Dy(); y += s.FrameH {
		for x := 0; x < b.Dx(); x++ {
			img.Set(x, y, line)
		}
	}
	for fy := 0; fy < b.Dy(); fy += s.FrameH {
		for fx := 0; fx < b.Dx(); fx += s.FrameW {
			for d := -2; d <= 2; d++ {
				img.Set(fx+s.AnchorX+d, fy+s.AnchorY, rgb(255, 60, 60))
				img.Set(fx+s.AnchorX, fy+s.AnchorY+d, rgb(255, 60, 60))
			}
		}
	}
	return img
}

// ─── Esqueleto e poses ───────────────────────────────────────────────────────
//
// Coordenadas do esqueleto: personagem olhando para a DIREITA, origem nos pés
// (a âncora), y negativo = para cima. Altura padrão ~43 px (escala 1).

type pt struct{ x, y float64 }

func (a pt) add(b pt) pt      { return pt{a.x + b.x, a.y + b.y} }
func (a pt) sub(b pt) pt      { return pt{a.x - b.x, a.y - b.y} }
func (a pt) mul(k float64) pt { return pt{a.x * k, a.y * k} }
func (a pt) dot(b pt) float64 { return a.x*b.x + a.y*b.y }
func (a pt) norm() pt         { l := math.Hypot(a.x, a.y); return pt{a.x / l, a.y / l} }

type pose struct {
	head, neck, hip pt
	fArm, bArm      [3]pt // ombro, cotovelo, mão  (f = braço da frente, b = de trás)
	fLeg, bLeg      [3]pt // quadril, joelho, pé
}

func (p *pose) points() []*pt {
	return []*pt{&p.head, &p.neck, &p.hip,
		&p.fArm[0], &p.fArm[1], &p.fArm[2], &p.bArm[0], &p.bArm[1], &p.bArm[2],
		&p.fLeg[0], &p.fLeg[1], &p.fLeg[2], &p.bLeg[0], &p.bLeg[1], &p.bLeg[2]}
}

func (p *pose) transform(fn func(pt) pt) {
	for _, q := range p.points() {
		*q = fn(*q)
	}
}

// moveUpper desloca cabeça, pescoço e braços (o tronco "inclina").
func (p *pose) moveUpper(dx, dy float64) {
	for _, q := range []*pt{&p.head, &p.neck, &p.fArm[0], &p.fArm[1], &p.fArm[2], &p.bArm[0], &p.bArm[1], &p.bArm[2]} {
		q.x += dx
		q.y += dy
	}
}

func (p *pose) setHip(x, y float64) {
	p.hip = pt{x, y}
	p.fLeg[0], p.bLeg[0] = pt{x + 2, y}, pt{x - 2, y}
}

// legs: joelhos e pés em coordenadas absolutas (pés costumam ficar no chão).
func (p *pose) legs(fk, ff, bk, bf pt) {
	p.fLeg[1], p.fLeg[2], p.bLeg[1], p.bLeg[2] = fk, ff, bk, bf
}

// arms: cotovelo e mão RELATIVOS ao ombro (acompanham o tronco).
func (p *pose) arms(fe, fh, be, bh pt) {
	p.fArm[1], p.fArm[2] = p.fArm[0].add(fe), p.fArm[0].add(fh)
	p.bArm[1], p.bArm[2] = p.bArm[0].add(be), p.bArm[0].add(bh)
}

func (p *pose) guard() { p.arms(pt{3, 6}, pt{7, 3}, pt{1, 7}, pt{6, 4}) }

// rotate gira o boneco inteiro (graus; negativo = cai para trás).
func (p *pose) rotate(deg float64, c pt) {
	s, co := math.Sincos(deg * math.Pi / 180)
	p.transform(func(q pt) pt {
		d := q.sub(c)
		return pt{c.x + d.x*co - d.y*s, c.y + d.x*s + d.y*co}
	})
}

// layOnFloor centraliza no x e encosta o ponto mais baixo no chão.
func (p *pose) layOnFloor() {
	minX, maxX, maxY := math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, q := range p.points() {
		minX, maxX, maxY = math.Min(minX, q.x), math.Max(maxX, q.x), math.Max(maxY, q.y)
	}
	off := pt{-(minX + maxX) / 2, -maxY - 3}
	p.transform(func(q pt) pt { return q.add(off) })
}

func stand() pose {
	var p pose
	p.head, p.neck = pt{2, -38}, pt{1, -32}
	p.fArm[0], p.bArm[0] = pt{2, -31}, pt{-1, -31}
	p.setHip(0, -19)
	p.legs(pt{4, -10}, pt{5, 0}, pt{-3, -10}, pt{-5, 0})
	p.guard()
	return p
}

// makePose devolve a pose do quadro i da animação "name" (n quadros no total).
func makePose(name string, i, n int, lk look) (pose, bool) {
	p := stand()
	if name == "attack" && lk.attackAs != "" { // inimigos reaproveitam poses dos golpes
		name = lk.attackAs
	}
	switch name {
	case "idle": // respiração: o tronco sobe e desce
		b := []float64{0, 0, 1, 1}[i%4]
		p.moveUpper(0, b)
		p.setHip(0, -19+b*0.5)
		p.legs(pt{4, -10 + b*0.5}, pt{5, 0}, pt{-3, -10 + b*0.5}, pt{-5, 0})

	case "walk": // pernas alternam num ciclo (seno), braços balançam ao contrário
		ph := 2 * math.Pi * float64(i) / float64(n)
		s, c := math.Sin(ph), math.Cos(ph)
		fx, bob := 6*s, math.Abs(s)
		lf, lb := 3*math.Max(0, c), 3*math.Max(0, -c)
		p.moveUpper(0, bob)
		p.setHip(0, -19+bob)
		p.legs(pt{fx/2 + 3, -10 + bob*0.5 - lf}, pt{fx, -lf}, pt{-fx/2 + 2, -10 + bob*0.5 - lb}, pt{-fx, -lb})
		p.arms(pt{3 - fx*0.3, 6}, pt{7 - fx*0.5, 3}, pt{1 + fx*0.3, 7}, pt{5 + fx*0.5, 5})

	case "jump":
		if i == 0 { // subindo: pernas encolhidas
			p.legs(pt{6, -13}, pt{3, -6}, pt{1, -12}, pt{-4, -5})
			p.arms(pt{4, 4}, pt{8, 0}, pt{-2, 5}, pt{-5, 1})
		} else { // caindo: pernas esticando para aterrissar
			p.legs(pt{4, -10}, pt{5, -1}, pt{-2, -10}, pt{-4, -2})
			p.arms(pt{4, 5}, pt{9, 1}, pt{-3, 4}, pt{-7, 0})
		}

	case "jab": // braço da frente: 0 prepara, 1 estica, 2 recolhe
		switch i {
		case 0:
			p.arms(pt{1, 6}, pt{3, 2}, pt{1, 7}, pt{6, 4})
		case 1:
			p.moveUpper(2, 0)
			p.arms(pt{8, 0}, pt{17, 0}, pt{1, 7}, pt{6, 4})
		default:
			p.moveUpper(1, 0)
			p.arms(pt{6, 2}, pt{12, 1}, pt{1, 7}, pt{6, 4})
		}

	case "cross": // braço de trás, com giro do tronco
		switch i {
		case 0:
			p.moveUpper(-1, 0)
			p.arms(pt{3, 6}, pt{7, 3}, pt{-2, 6}, pt{0, 3})
		case 1:
			p.moveUpper(3, 0)
			p.arms(pt{1, 6}, pt{4, 4}, pt{8, 0}, pt{17, 0})
		default:
			p.moveUpper(1, 0)
			p.arms(pt{3, 6}, pt{7, 3}, pt{6, 2}, pt{11, 1})
		}

	case "finisher":
		finisher(&p, i, lk.finisher)

	case "jumpkick":
		if i == 0 {
			p.legs(pt{6, -13}, pt{3, -6}, pt{1, -12}, pt{-4, -5})
			p.arms(pt{4, 4}, pt{8, 0}, pt{-2, 5}, pt{-5, 1})
		} else {
			foot := pt{18, -12}
			if i == 2 {
				foot = pt{15, -10}
			}
			p.moveUpper(-2, 0)
			p.legs(pt{8, -14}, foot, pt{1, -12}, pt{-4, -6})
			p.arms(pt{-1, 5}, pt{-5, 2}, pt{2, 5}, pt{6, 2})
		}

	case "hurt": // tronco jogado para trás, braços soltos
		if i == 0 {
			p.moveUpper(-3, 1)
			p.head.x--
			p.arms(pt{-2, 5}, pt{-1, 11}, pt{-3, 5}, pt{-6, 9})
		} else {
			p.moveUpper(-2, 0)
			p.arms(pt{-1, 6}, pt{1, 11}, pt{-2, 6}, pt{-4, 10})
		}

	case "knockdown": // a pose de dor, girada: voando de costas
		p, _ = makePose("hurt", 0, 2, lk)
		p.rotate([]float64{-35, -65}[min(i, 1)], pt{0, -19})

	case "down": // deitado de barriga para cima
		p.arms(pt{-1, 7}, pt{-1, 13}, pt{1, 7}, pt{2, 13})
		p.legs(pt{1, -10}, pt{2, 0}, pt{-1, -10}, pt{-2, 0})
		p.rotate(-90, pt{0, 0})
		p.layOnFloor()

	case "getup":
		if i == 0 { // sentado
			p.setHip(-4, -5)
			p.legs(pt{3, -9}, pt{9, -1}, pt{1, -8}, pt{8, 0})
			p.neck, p.head = pt{-8, -17}, pt{-9, -23}
			p.fArm[0], p.bArm[0] = pt{-7, -16}, pt{-10, -16}
			p.arms(pt{4, 3}, pt{8, 7}, pt{-1, 6}, pt{-1, 11})
		} else { // ajoelhado, quase de pé
			p.moveUpper(1, 9)
			p.setHip(0, -10)
			p.legs(pt{7, -7}, pt{5, 0}, pt{-4, -3}, pt{-10, 0})
			p.arms(pt{3, 5}, pt{6, 9}, pt{1, 6}, pt{3, 10})
		}

	default:
		return p, false
	}
	return p, true
}

func finisher(p *pose, i int, style string) {
	switch style {
	case "kick": // chute alto: prepara o joelho, estica, recolhe
		switch i {
		case 0:
			p.moveUpper(-2, 0)
			p.legs(pt{8, -21}, pt{5, -12}, pt{-2, -10}, pt{-3, 0})
		case 1:
			p.moveUpper(-4, 1)
			p.legs(pt{9, -24}, pt{21, -30}, pt{-2, -10}, pt{-3, 0})
			p.arms(pt{-2, 6}, pt{-5, 9}, pt{3, 5}, pt{8, 2})
		default:
			p.moveUpper(-2, 0)
			p.legs(pt{9, -19}, pt{14, -12}, pt{-2, -10}, pt{-3, 0})
		}
	case "hammer": // marretada com as duas mãos
		switch i {
		case 0:
			p.moveUpper(-2, 0)
			p.arms(pt{2, -7}, pt{2, -16}, pt{0, -7}, pt{2, -16})
		case 1:
			p.moveUpper(3, 2)
			p.setHip(1, -18)
			p.legs(pt{6, -9}, pt{7, 0}, pt{-3, -9}, pt{-6, 0})
			p.arms(pt{8, -2}, pt{16, 8}, pt{8, -1}, pt{15, 9})
		default:
			p.moveUpper(2, 1)
			p.arms(pt{7, 1}, pt{13, 8}, pt{7, 2}, pt{12, 9})
		}
	default: // uppercut: agacha e sobe com o punho
		switch i {
		case 0:
			p.moveUpper(1, 4)
			p.setHip(0, -16)
			p.legs(pt{6, -8}, pt{6, 0}, pt{-2, -8}, pt{-6, 0})
			p.arms(pt{3, 7}, pt{6, 11}, pt{1, 6}, pt{6, 3})
		case 1:
			p.moveUpper(2, -2)
			p.setHip(1, -20)
			p.legs(pt{4, -10}, pt{5, 0}, pt{-3, -10}, pt{-6, 0})
			p.arms(pt{6, -3}, pt{8, -14}, pt{0, 7}, pt{4, 4})
		default:
			p.moveUpper(1, 0)
			p.arms(pt{5, 1}, pt{8, -7}, pt{1, 7}, pt{6, 4})
		}
	}
}

// ─── Pintura ─────────────────────────────────────────────────────────────────

type canvas struct{ img *image.RGBA }

// fill pinta todo pixel do retângulo cujo centro satisfaz inside().
func (c canvas) fill(x0, y0, x1, y1 float64, inside func(p pt) bool, col func(p pt) color.RGBA) {
	b := c.img.Bounds()
	for y := max(b.Min.Y, int(math.Floor(y0))); y <= min(b.Max.Y-1, int(math.Ceil(y1))); y++ {
		for x := max(b.Min.X, int(math.Floor(x0))); x <= min(b.Max.X-1, int(math.Ceil(x1))); x++ {
			p := pt{float64(x) + 0.5, float64(y) + 0.5}
			if inside(p) {
				c.img.SetRGBA(x, y, col(p))
			}
		}
	}
}

func solid(c color.RGBA) func(pt) color.RGBA { return func(pt) color.RGBA { return c } }

func (c canvas) disc(o pt, r float64, col color.RGBA) {
	c.fill(o.x-r, o.y-r, o.x+r, o.y+r, func(p pt) bool { return p.sub(o).dot(p.sub(o)) <= r*r }, solid(col))
}

// seg = "salsicha": segmento grosso com pontas arredondadas (membros, tronco).
func (c canvas) seg(a, b pt, r float64, col color.RGBA) {
	ab := b.sub(a)
	l2 := ab.dot(ab)
	c.fill(math.Min(a.x, b.x)-r, math.Min(a.y, b.y)-r, math.Max(a.x, b.x)+r, math.Max(a.y, b.y)+r,
		func(p pt) bool {
			t := 0.0
			if l2 > 0 {
				t = math.Max(0, math.Min(1, p.sub(a).dot(ab)/l2))
			}
			d := p.sub(a.add(ab.mul(t)))
			return d.dot(d) <= r*r
		}, solid(col))
}

func render(img *image.RGBA, p pose, lk look, ax, ay float64) {
	p.transform(func(q pt) pt { return pt{ax + q.x*lk.scale, ay + q.y*lk.scale} })
	c := canvas{img}

	// Do fundo para a frente: braço/perna de trás (mais escuros), tronco, perna da frente, cabeça, braço da frente.
	drawArm(c, p.bArm, lk, 0.72)
	drawLeg(c, p.bLeg, lk, 0.72)
	c.seg(p.neck, p.hip, lk.torsoR, lk.shirt)
	c.disc(p.hip, lk.torsoR*0.85, lk.pants)
	drawLeg(c, p.fLeg, lk, 1)
	drawHead(c, p, lk)
	drawArm(c, p.fArm, lk, 1)
}

func drawArm(c canvas, a [3]pt, lk look, k float64) {
	upper := lk.skin
	if lk.sleeves {
		upper = lk.shirt
	}
	c.seg(a[0], a[1], lk.armR, shade(upper, k))
	c.seg(a[1], a[2], lk.armR*0.9, shade(lk.skin, k))
	c.disc(a[2], lk.armR+0.6, shade(lk.skin, k)) // punho
}

func drawLeg(c canvas, l [3]pt, lk look, k float64) {
	c.seg(l[0], l[1], lk.legR, shade(lk.pants, k))
	c.seg(l[1], l[2], lk.legR*0.9, shade(lk.pants, k))
	c.seg(l[2], l[2].add(pt{2, 0}), lk.legR*0.8, shade(lk.shoes, k)) // sapato
}

func drawHead(c canvas, p pose, lk look) {
	r, h := lk.headR, p.head
	up := h.sub(p.neck).norm() // "para cima" da cabeça (funciona com o boneco girado)
	fwd := pt{-up.y, up.x}     // "para frente" (para onde olha)

	// Acessórios atrás/em cima da cabeça.
	switch lk.hairStyle {
	case "mohawk": // espetado para cima
		c.disc(h.add(up.mul(r+0.5)), 1.6, lk.hair)
		c.disc(h.add(up.mul(r+2)).sub(fwd.mul(1)), 1.3, lk.hair)
		c.disc(h.add(up.mul(r)).sub(fwd.mul(2.5)), 1.4, lk.hair)
	case "bandana":
		c.disc(h.sub(fwd.mul(r+1)).add(up.mul(r*0.25)), 1.5, lk.accent)
		c.disc(h.sub(fwd.mul(r+3.5)), 1.3, lk.accent)
	case "ponytail":
		c.disc(h.sub(fwd.mul(r+3.5)).sub(up.mul(2.5)), 1.5, lk.hair)
		c.disc(h.sub(fwd.mul(r+2.5)), 1.8, lk.hair)
		c.disc(h.sub(fwd.mul(r+0.5)).add(up.mul(r*0.4)), 2, lk.hair)
		c.disc(h.sub(fwd.mul(r-0.5)).add(up.mul(r*0.4)), 1.2, lk.accent)
	}

	c.fill(h.x-r, h.y-r, h.x+r, h.y+r,
		func(q pt) bool { d := q.sub(h); return d.dot(d) <= r*r },
		func(q pt) color.RGBA {
			d := q.sub(h)
			u, f := d.dot(up)/r, d.dot(fwd)/r // posição na cabeça, de -1 a 1
			switch lk.hairStyle {
			case "bandana":
				if u > 0.1 && u < 0.4 {
					return lk.accent
				}
				if u >= 0.4 || f < -0.45 {
					return lk.hair
				}
			case "ponytail":
				if u > 0.3 || f < -0.35 {
					return lk.hair
				}
			case "bald": // careca com barba
				if u < -0.15 && f > -0.5 {
					return lk.hair
				}
			case "mohawk": // moicano: faixa estreita no topo, lados raspados
				if u > 0.45 && math.Abs(f) < 0.35 {
					return lk.hair
				}
			case "buzz": // cabelo raspado
				if u > 0.5 || (f < -0.55 && u > -0.2) {
					return lk.hair
				}
			}
			return lk.skin
		})
	e := h.add(fwd.mul(r * 0.45)).add(up.mul(r * 0.05))
	c.img.SetRGBA(int(e.x), int(e.y), eyeCol)
}

// outline: contorno escuro de 1px em volta do desenho (cara de pixel art).
func outline(img *image.RGBA) {
	b := img.Bounds()
	src := image.NewRGBA(b)
	draw.Draw(src, b, img, b.Min, draw.Src)
	opaque := func(x, y int) bool {
		return image.Pt(x, y).In(b) && src.RGBAAt(x, y).A > 0
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if !opaque(x, y) && (opaque(x-1, y) || opaque(x+1, y) || opaque(x, y-1) || opaque(x, y+1)) {
				img.SetRGBA(x, y, outlineCol)
			}
		}
	}
}

// ─── Utilidades ──────────────────────────────────────────────────────────────

func rgb(r, g, b uint8) color.RGBA { return color.RGBA{r, g, b, 255} }

func shade(c color.RGBA, k float64) color.RGBA {
	m := func(v uint8) uint8 { return uint8(math.Min(255, float64(v)*k)) }
	return color.RGBA{m(c.R), m(c.G), m(c.B), c.A}
}

func savePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func must(err error) {
	if err != nil {
		log.Fatal(fmt.Errorf("erro: %w", err))
	}
}
