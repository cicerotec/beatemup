package main

import "math"

// ─── Esqueleto e poses ───────────────────────────────────────────────────────
//
// Coordenadas do esqueleto: personagem olhando para a DIREITA, origem nos pés
// (a âncora), y negativo = para cima. Altura ~43 unidades; o pintor multiplica
// por skeletonScale (e pela escala de cada personagem) para chegar aos pixels.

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
