package main

// ─── O pintor ───────────────────────────────────────────────────────────────
//
// Cada parte do corpo é um VOLUME: um "cilindro com pontas redondas" (cápsula)
// entre dois pontos, ou uma esfera. Para cada pixel calculamos para onde
// aquela superfície está virada (a normal) e quanto ela recebe da luz, que
// vem de cima à esquerda, na frente do personagem.
//
// A luz vira um TOM de uma rampa de cores do material (é assim que pixel art
// é sombreada à mão: poucas cores bem escolhidas, não um degradê):
//
//	0 sombra funda · 1 sombra · 2 base · 3 luz · 4 brilho (só materiais brilhantes)
//
// As sombras puxam para o roxo/azul e as luzes para o amarelo: isso dá vida
// às cores ("hue shifting").
//
// Depois de pintar tudo, duas passadas de contorno:
//   - contorno INTERNO: onde uma parte da frente encosta numa de trás (braço
//     sobre o tronco), a borda dela escurece, separando as formas;
//   - contorno EXTERNO: 1px em volta do personagem, na cor escura do material
//     vizinho ("selective outline"), em vez de preto puro.

import (
	"image"
	"image/color"
	"math"
)

// skeletonScale converte unidades do esqueleto (pose.go) em pixels.
// Com 1.85, um personagem de escala 1 fica com ~80px de altura.
const skeletonScale = 1.85

// luz: de cima, da esquerda e de frente (x, y, z), normalizada.
var light = func() [3]float64 {
	x, y, z := -0.5, -0.7, 0.55
	l := math.Sqrt(x*x + y*y + z*z)
	return [3]float64{x / l, y / l, z / l}
}()

// ─── Materiais ──────────────────────────────────────────────────────────────

type material struct {
	tones [5]color.RGBA
	out   color.RGBA // cor do contorno externo
	shiny bool       // tem o tom 4 (couro, careca...)
}

func newMaterial(base color.RGBA, shiny bool) *material {
	cool, warm := rgb(70, 50, 120), rgb(255, 236, 190)
	return &material{
		tones: [5]color.RGBA{
			mix(shade(base, 0.5), cool, 0.22),
			mix(shade(base, 0.74), cool, 0.12),
			base,
			mix(shade(base, 1.16), warm, 0.12),
			mix(shade(base, 1.38), warm, 0.32),
		},
		out:   mix(shade(base, 0.28), rgb(16, 10, 24), 0.5),
		shiny: shiny,
	}
}

// tone escolhe o tom pela intensidade de luz i (-1 a 1). shift < 0 escurece
// (membros do lado de trás do corpo).
func (m *material) tone(i float64, shift int) color.RGBA {
	t := 0
	switch {
	case i > 0.9:
		t = 4
	case i > 0.7:
		t = 3
	case i > 0.36:
		t = 2
	case i > 0.0:
		t = 1
	}
	t = max(0, min(4, t+shift))
	if t == 4 && !m.shiny {
		t = 3
	}
	return m.tones[t]
}

// ─── Tela de pintura ────────────────────────────────────────────────────────

type cell struct {
	c         color.RGBA
	id, grp   int       // id = ordem de pintura; grp = parte do corpo
	m         *material // nil em pixels "à mão"
	set       bool
	fixed     bool // pixel desenhado à mão/detalhe: sem contorno interno
	noOutline bool // já tem contorno próprio (cabeça desenhada à mão)
}

type painter struct {
	w, h  int
	cells []cell
	next  int
}

func newPainter(w, h int) *painter {
	return &painter{w: w, h: h, cells: make([]cell, w*h)}
}

func (p *painter) at(x, y int) *cell {
	if x < 0 || y < 0 || x >= p.w || y >= p.h {
		return nil
	}
	return &p.cells[y*p.w+x]
}

// shade3 = intensidade de luz de um ponto numa esfera de raio r, deslocado d do centro.
func shade3(d pt, r float64) float64 {
	dd := d.dot(d) / (r * r)
	nz := math.Sqrt(math.Max(0, 1-dd))
	return d.x/r*light[0] + d.y/r*light[1] + nz*light[2]
}

// capsule pinta um volume entre a e b (a == b: esfera).
func (p *painter) capsule(a, b pt, r float64, m *material, grp, shift int) {
	p.next++
	id := p.next
	ab := b.sub(a)
	l2 := ab.dot(ab)
	x0, x1 := int(math.Floor(math.Min(a.x, b.x)-r)), int(math.Ceil(math.Max(a.x, b.x)+r))
	y0, y1 := int(math.Floor(math.Min(a.y, b.y)-r)), int(math.Ceil(math.Max(a.y, b.y)+r))
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			c := p.at(x, y)
			if c == nil {
				continue
			}
			q := pt{float64(x) + 0.5, float64(y) + 0.5}
			t := 0.0
			if l2 > 0 {
				t = math.Max(0, math.Min(1, q.sub(a).dot(ab)/l2))
			}
			d := q.sub(a.add(ab.mul(t))) // do eixo até o pixel = a normal
			if d.dot(d) > r*r {
				continue
			}
			*c = cell{c: m.tone(shade3(d, r), shift), id: id, grp: grp, m: m, set: true}
		}
	}
}

// dot pinta um pixel de detalhe (olho, sobrancelha...).
func (p *painter) dot(q pt, col color.RGBA, grp int) {
	c := p.at(int(math.Floor(q.x)), int(math.Floor(q.y)))
	if c == nil {
		return
	}
	p.next++
	m := c.m
	*c = cell{c: col, id: p.next, grp: grp, m: m, set: true, fixed: true}
}

// image aplica os contornos e devolve a imagem final.
func (p *painter) image() *image.RGBA {
	src := append([]cell(nil), p.cells...)
	get := func(x, y int) *cell {
		if x < 0 || y < 0 || x >= p.w || y >= p.h {
			return nil
		}
		return &src[y*p.w+x]
	}
	nb := [4][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}}

	// Contorno interno: borda de uma parte que está na frente de outra.
	for y := 0; y < p.h; y++ {
		for x := 0; x < p.w; x++ {
			a := get(x, y)
			if !a.set || a.fixed || a.m == nil {
				continue
			}
			for _, d := range nb {
				b := get(x+d[0], y+d[1])
				if b != nil && b.set && b.id < a.id && b.grp != a.grp {
					p.cells[y*p.w+x].c = a.m.tones[0]
					break
				}
			}
		}
	}

	// Contorno externo.
	img := image.NewRGBA(image.Rect(0, 0, p.w, p.h))
	for y := 0; y < p.h; y++ {
		for x := 0; x < p.w; x++ {
			c := &p.cells[y*p.w+x]
			if c.set {
				img.SetRGBA(x, y, c.c)
				continue
			}
			for _, d := range nb {
				b := get(x+d[0], y+d[1])
				if b != nil && b.set && !b.noOutline {
					out := handOutline
					if b.m != nil {
						out = b.m.out
					}
					img.SetRGBA(x, y, out)
					break
				}
			}
		}
	}
	return img
}

// ─── O corpo ────────────────────────────────────────────────────────────────

// Grupos: partes do mesmo grupo não ganham contorno interno entre si.
const (
	gBackArm = iota + 1
	gBackLeg
	gHair
	gPelvis
	gTorso
	gShirt
	gBelt
	gFrontLeg
	gHead
	gFrontArm
)

type mats struct {
	skin, hair, shaved, stubble, facial, shirt, pants, shoes, sole *material
	jacket, sleeve, hands, belt, tie, accent                       *material
}

func (lk look) materials() mats {
	or := func(c, def color.RGBA) color.RGBA {
		if c.A == 0 {
			return def
		}
		return c
	}
	sleeve := or(lk.sleeveCol, lk.shirt)
	if lk.jacket {
		sleeve = lk.jacketCol
	}
	return mats{
		skin:    newMaterial(lk.skin, lk.shinySkin),
		hair:    newMaterial(lk.hair, true),
		shaved:  newMaterial(mix(lk.skin, lk.hair, 0.65), false),
		stubble: newMaterial(mix(lk.skin, or(lk.facialCol, lk.hair), 0.4), false),
		facial:  newMaterial(or(lk.facialCol, lk.hair), false),
		shirt:   newMaterial(lk.shirt, false),
		pants:   newMaterial(lk.pants, false),
		shoes:   newMaterial(lk.shoes, true),
		sole:    newMaterial(rgb(40, 36, 40), false),
		jacket:  newMaterial(lk.jacketCol, true),
		sleeve:  newMaterial(sleeve, lk.jacket),
		hands:   newMaterial(or(lk.hands, lk.skin), lk.shinySkin),
		belt:    newMaterial(or(lk.belt, rgb(30, 26, 26)), false),
		tie:     newMaterial(or(lk.tie, rgb(150, 30, 40)), false),
		accent:  newMaterial(or(lk.accent, rgb(210, 170, 60)), true),
	}
}

func lerp(a, b pt, t float64) pt { return a.add(b.sub(a).mul(t)) }

func renderFrame(p pose, lk look, w, h int, ax, ay float64, frame int) *image.RGBA {
	s := skeletonScale * lk.scale
	p.transform(func(q pt) pt { return pt{ax + q.x*s, ay + q.y*s} })
	pn := newPainter(w, h)
	m := lk.materials()

	// Do fundo para a frente.
	drawArm(pn, p.bArm, lk, m, gBackArm, -1)
	drawLeg(pn, p.bLeg, lk, m, gBackLeg, -1)
	drawHairBehind(pn, p, lk, m, frame)
	drawTorso(pn, p, lk, m)
	drawLeg(pn, p.fLeg, lk, m, gFrontLeg, 0)
	drawHead(pn, p, lk, m, frame)
	drawArm(pn, p.fArm, lk, m, gFrontArm, 0)
	return pn.image()
}

func drawArm(pn *painter, a [3]pt, lk look, m mats, g, sh int) {
	upper, fore := m.skin, m.skin
	switch lk.sleeves {
	case "short", "rolled":
		upper = m.sleeve
	case "long":
		upper, fore = m.sleeve, m.sleeve
	}
	pn.capsule(a[0], a[1], lk.armR, upper, g, sh)
	pn.capsule(a[1], a[2], lk.armR*0.88, fore, g, sh)
	switch lk.sleeves {
	case "short": // barra da manga
		pn.capsule(lerp(a[0], a[1], 0.45), lerp(a[0], a[1], 0.6), lk.armR*1.08, m.sleeve, g, sh-1)
	case "rolled": // manga dobrada acima do cotovelo
		pn.capsule(lerp(a[0], a[1], 0.7), lerp(a[0], a[1], 0.9), lk.armR*1.12, m.sleeve, g, sh)
	case "long": // punho da manga
		pn.capsule(lerp(a[1], a[2], 0.7), lerp(a[1], a[2], 0.8), lk.armR*0.95, m.sleeve, g, sh-1)
	}
	if lk.handsLen > 0 { // bandagem / luva
		pn.capsule(lerp(a[1], a[2], 1-lk.handsLen), a[2], lk.armR*0.9, m.hands, g, sh)
	}
	pn.capsule(a[2], a[2], lk.armR+1.1, m.hands, g, sh) // punho fechado
}

func drawLeg(pn *painter, l [3]pt, lk look, m mats, g, sh int) {
	pn.capsule(l[0], l[1], lk.legR, m.pants, g, sh)
	pn.capsule(l[1], l[2], lk.legR*0.88, m.pants, g, sh)
	pn.capsule(lerp(l[1], l[2], 1-lk.bootLen), l[2], lk.legR*0.95, m.shoes, g, sh)
	f := l[2]
	pn.capsule(f.add(pt{-1, -lk.legR * 0.6}), f.add(pt{lk.legR * 1.3, -lk.legR * 0.6}), lk.legR*0.72, m.shoes, g, sh)
	pn.capsule(f.add(pt{-1.5, -0.6}), f.add(pt{lk.legR * 1.6, -0.6}), 0.9, m.sole, g, sh) // sola
}

func drawTorso(pn *painter, p pose, lk look, m mats) {
	up := p.neck.sub(p.hip).norm()
	fwd := pt{-up.y, up.x}
	chest := lerp(p.neck, p.hip, 0.32).add(fwd.mul(lk.chestR * 0.28)) // peito projetado para a frente (costas retas)
	top := m.shirt
	if lk.jacket {
		top = m.jacket
	}

	pn.capsule(p.hip, p.hip, lk.waistR*0.98, m.pants, gPelvis, 0) // quadril
	hem := p.hip.sub(up.mul(lk.waistR * 0.3))                     // jaqueta: desce até o quadril
	if !lk.jacket {
		hem = p.hip.add(up.mul(lk.waistR * 0.55)) // camisa: termina no cinto
	}
	pn.capsule(p.neck, hem, lk.waistR, top, gTorso, 0)
	pn.capsule(chest, chest, lk.chestR, top, gTorso, 0) // peito

	if lk.sleeves == "none" { // regata: colo à mostra
		pn.capsule(p.neck.add(fwd.mul(1.5)), p.neck.add(fwd.mul(1.5)), lk.chestR*0.42, m.skin, gShirt, 0)
	}
	if lk.jacket {
		// camiseta aparecendo na abertura da jaqueta
		a := chest.add(fwd.mul(lk.chestR * 0.55)).add(up.mul(lk.chestR * 0.5))
		b := p.hip.add(fwd.mul(lk.waistR * 0.55)).add(up.mul(lk.waistR * 0.15))
		pn.capsule(a, b, lk.chestR*0.33, m.shirt, gShirt, 0)
		// gola levantada atrás do pescoço
		pn.capsule(p.neck.sub(fwd.mul(lk.chestR*0.4)), p.neck.add(up.mul(2)).sub(fwd.mul(lk.chestR*0.15)), lk.chestR*0.3, m.jacket, gShirt, 0)
	}
	if lk.hasTie {
		a := chest.add(fwd.mul(lk.chestR * 0.8)).add(up.mul(lk.chestR * 0.55))
		pn.capsule(a, a.sub(up.mul(lk.chestR*1.3)), 1.2, m.tie, gShirt, 0)
	}
	if lk.hasBelt {
		b := p.hip.add(up.mul(lk.waistR * 0.45))
		from := -0.95
		if lk.jacket {
			from = 0.3 // só aparece na abertura
		}
		pn.capsule(b.add(fwd.mul(lk.waistR*from)), b.add(fwd.mul(lk.waistR*0.95)), 1.4, m.belt, gBelt, 0)
		pn.dot(b.add(fwd.mul(lk.waistR*0.75)), m.accent.tones[3], gBelt) // fivela
		pn.dot(b.add(fwd.mul(lk.waistR*0.75)).add(pt{1, 0}), m.accent.tones[2], gBelt)
	}
}

// ─── Cabeça ─────────────────────────────────────────────────────────────────

var handOutline = rgb(36, 20, 22)

func headAxes(p pose) (up, fwd pt) {
	up = p.head.sub(p.neck).norm()
	return up, pt{-up.y, up.x}
}

// drawHairBehind: o que fica ATRÁS da cabeça e do tronco (rabo de cavalo, pontas da bandana).
func drawHairBehind(pn *painter, p pose, lk look, m mats, frame int) {
	up, fwd := headAxes(p)
	h, r := p.head, lk.headR
	flutter := float64(frame%2) * 0.8
	switch {
	case lk.headMap != nil && lk.bandanaKnot != nil:
		knot := h.add(rotate(lk.bandanaKnot.sub(lk.headCenter), up))
		pn.capsule(knot, knot.add(rotate(pt{-6, 2.5 + flutter}, up)), 1.8, m.accent, gHair, 0)
		pn.capsule(knot, knot.add(rotate(pt{-4.5, 6 - flutter}, up)), 1.5, m.accent, gHair, -1)
	case lk.hairStyle == "ponytail":
		a := h.sub(fwd.mul(r * 0.85)).add(up.mul(r * 0.35))
		b := h.sub(fwd.mul(r + 4)).sub(up.mul(r*0.15 - flutter))
		c := h.sub(fwd.mul(r + 5.5)).sub(up.mul(r * 1.0))
		pn.capsule(a, b, 2.8, m.hair, gHair, 0)
		pn.capsule(b, c, 2.1, m.hair, gHair, 0)
		pn.capsule(a, a, 2.0, m.accent, gHair, 0) // elástico
	}
}

// rotate gira um vetor do espaço da cabeça (x para a frente, y para baixo) pela inclinação da cabeça.
func rotate(v, up pt) pt {
	// up = (0,-1) → sem rotação.
	cos, sin := -up.y, up.x
	return pt{v.x*cos - v.y*sin, v.x*sin + v.y*cos}
}

func drawHead(pn *painter, p pose, lk look, m mats, frame int) {
	up, fwd := headAxes(p)
	h := p.head
	// pescoço
	pn.capsule(p.neck, lerp(p.neck, h, 0.6), lk.waistR*0.42, m.skin, gHead, 0)

	if lk.headMap != nil {
		drawHeadMap(pn, h, up, lk)
		return
	}

	r := lk.headR
	jaw := h.add(fwd.mul(r * 0.25)).sub(up.mul(r * 0.45))
	jr := r * 0.7

	classify := func(u, f float64) *material {
		switch lk.hairStyle {
		case "ponytail":
			if u > 0.3 || f < -0.35 {
				return m.hair
			}
		case "mohawk":
			if u > 0.5 && math.Abs(f) < 0.3 {
				return m.hair
			}
			if u > 0.35 || f < -0.5 {
				return m.shaved
			}
		case "buzz":
			if u > 0.42 || (f < -0.5 && u > -0.3) {
				return m.shaved
			}
		}
		switch lk.facial {
		case "beard":
			if u < -0.48 && f > -0.55 {
				return m.facial
			}
			if u < -0.25 && f > -0.55 {
				return m.stubble
			}
		case "stubble":
			if u < -0.25 && f > -0.4 {
				return m.stubble
			}
		}
		return m.skin
	}

	pn.next++
	id := pn.next
	ext := r + jr
	for y := int(h.y - ext - 1); y <= int(h.y+ext+1); y++ {
		for x := int(h.x - ext - 1); x <= int(h.x+ext+1); x++ {
			c := pn.at(x, y)
			if c == nil {
				continue
			}
			q := pt{float64(x) + 0.5, float64(y) + 0.5}
			d, e := q.sub(h), q.sub(jaw)
			var n pt
			var rr float64
			switch {
			case d.dot(d) <= r*r:
				n, rr = d, r
			case e.dot(e) <= jr*jr:
				n, rr = e, jr
			default:
				continue
			}
			mt := classify(d.dot(up)/r, d.dot(fwd)/r)
			*c = cell{c: mt.tone(shade3(n, rr), 0), id: id, grp: gHead, m: mt, set: true}
		}
	}

	// nariz, orelha
	pn.capsule(h.add(fwd.mul(r*0.8)).sub(up.mul(r*0.05)), h.add(fwd.mul(r*1.05)).sub(up.mul(r*0.25)), 1.3, m.skin, gHead, 0)
	if lk.hairStyle != "ponytail" {
		ear := h.sub(fwd.mul(r * 0.1)).sub(up.mul(r * 0.12))
		pn.capsule(ear, ear, 1.9, m.skin, gHead, -1)
		pn.dot(ear, m.skin.tones[0], gHead)
	}
	// olho (branco + pupila), sobrancelha, boca
	e := h.add(fwd.mul(r * 0.5)).add(up.mul(r * 0.05))
	pn.dot(e, rgb(236, 232, 226), gHead)
	pn.dot(e.add(fwd), rgb(24, 18, 22), gHead)
	browCol := m.hair.tones[0]
	if lk.hairStyle == "bald" || lk.hairStyle == "buzz" || lk.hairStyle == "mohawk" {
		browCol = m.facial.tones[1]
	}
	for k := -1.0; k <= 1; k++ {
		pn.dot(e.add(up.mul(1.6)).add(fwd.mul(k)), browCol, gHead)
	}
	pn.dot(h.add(fwd.mul(r*0.72)).sub(up.mul(r*0.62)), m.skin.tones[0], gHead)

	// por cima da cabeça
	if lk.hairStyle == "mohawk" {
		pn.capsule(h.add(up.mul(r*0.9)).sub(fwd.mul(r*0.7)), h.add(up.mul(r*1.3)).add(fwd.mul(r*0.35)), 2.4, m.hair, gHead, 0)
	}
}

// drawHeadMap copia a cabeça desenhada à mão (looks.go), girando junto com o
// corpo quando ele está inclinado (queda, deitado).
func drawHeadMap(pn *painter, h, up pt, lk look) {
	ang := math.Atan2(up.x, -up.y)
	if math.Abs(ang) < 0.25 { // quase em pé: sem girar, para manter os pixels nítidos
		up = pt{0, -1}
	}
	cos, sin := -up.y, up.x
	rows := lk.headMap
	pn.next++
	id := pn.next
	ext := float64(len(rows)) + 2
	for y := int(h.y - ext); y <= int(h.y+ext); y++ {
		for x := int(h.x - ext); x <= int(h.x+ext); x++ {
			c := pn.at(x, y)
			if c == nil {
				continue
			}
			// rotação inversa: do pixel da tela para o pixel do desenho
			d := pt{float64(x) + 0.5 - h.x, float64(y) + 0.5 - h.y}
			lx := d.x*cos + d.y*sin + lk.headCenter.x
			ly := -d.x*sin + d.y*cos + lk.headCenter.y
			mx, my := int(math.Floor(lx)), int(math.Floor(ly))
			if my < 0 || my >= len(rows) || mx < 0 || mx >= len(rows[my]) {
				continue
			}
			col, ok := lk.headPal[rows[my][mx]]
			if !ok {
				continue
			}
			*c = cell{c: col, id: id, grp: gHead, set: true, fixed: true, noOutline: true}
		}
	}
}

// ─── Cores ──────────────────────────────────────────────────────────────────

func rgb(r, g, b uint8) color.RGBA { return color.RGBA{r, g, b, 255} }

func shade(c color.RGBA, k float64) color.RGBA {
	m := func(v uint8) uint8 { return uint8(math.Min(255, float64(v)*k)) }
	return color.RGBA{m(c.R), m(c.G), m(c.B), c.A}
}

func mix(a, b color.RGBA, t float64) color.RGBA {
	m := func(x, y uint8) uint8 { return uint8(float64(x)*(1-t) + float64(y)*t) }
	return color.RGBA{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), 255}
}
