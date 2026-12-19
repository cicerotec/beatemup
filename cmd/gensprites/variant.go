package main

// ─── Variantes: um personagem novo a partir da arte de outro ────────────────
//
// Truque clássico dos beat 'em ups: aproveitar o corpo já desenhado e trocar
// cabeça e roupa. Para cada quadro da arte de origem:
//
//  1. separa os materiais pela cor (cabelo, pele, jaqueta, jeans, bota...);
//  2. apaga a cabeça original;
//  3. repinta cada material com outra rampa de cores, mantendo luz e sombra;
//  4. cola a cabeça nova (art/<id>_head.png), girada quando ele está caindo.

import (
	"image"
	"image/color"
	"math"
)

// variant descreve o personagem derivado.
type variant struct {
	base string // id da arte de origem (art/<base>.png)
	head string // PNG da cabeça nova, no tamanho da arte de origem

	headX, headY float64 // ponto do PNG que fica no centro do cabelo original
	headScale    float64 // tamanho da cabeça (1 = igual ao da arte)

	skin, jacket, shirt, pants, boots ramp // vazia = mantém a cor da arte
}

// ramp: tons do mais escuro ao mais claro.
type ramp []color.NRGBA

func (r ramp) at(t float64) color.NRGBA {
	t = max(0, min(t, 0.9999)) * float64(len(r)-1)
	i := int(t)
	f, a, b := t-float64(i), r[i], r[i+1]
	m := func(p, q uint8) uint8 { return uint8(float64(p)*(1-f) + float64(q)*f) }
	return color.NRGBA{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), 255}
}

func tones(hex ...uint32) (r ramp) {
	for _, h := range hex {
		r = append(r, color.NRGBA{uint8(h >> 16), uint8(h >> 8), uint8(h), 255})
	}
	return r
}

// headTurn: giro da cabeça, em graus, nos quadros em que ela não está de pé.
// old é o giro na arte original (para apagar); new, o da cabeça colada.
type headTurn struct{ old, new float64 }

var headTurns = map[string][]headTurn{
	"knockdown": {{-78, -78}, {-82, -82}},
	"down":      {{-8, -78}}, // na arte ele olha para nós; a nova olha para o céu
}

type part uint8 // material de um pixel

const (
	mNone part = iota
	mDark      // contorno e linhas internas
	mHair
	mSkin
	mJacket
	mShirt
	mPants
	mBoots
	mHead // qualquer coisa da cabeça original (será apagada)
)

// buildVariant devolve uma cópia da arte de origem com o visual trocado.
// cells são os quadros (já encontrados por findRows) de cada animação.
func buildVariant(src, head *image.NRGBA, v variant, cells map[string][]image.Rectangle, stretch func(anim string) (x, y float64)) *image.NRGBA {
	out := image.NewNRGBA(src.Bounds())
	for name, list := range cells {
		for i, c := range list {
			var turn headTurn
			if a := headTurns[name]; i < len(a) {
				turn = a[i]
			}
			sx, sy := stretch(name)
			v.paint(out, src, head, c, turn, sx, sy)
		}
	}
	return out
}

func (v variant) paint(out, src, head *image.NRGBA, c image.Rectangle, turn headTurn, sx, sy float64) {
	w, h := c.Dx(), c.Dy()
	mat := make([]part, w*h)
	at := func(x, y int) part {
		if x < 0 || y < 0 || x >= w || y >= h {
			return mNone
		}
		return mat[y*w+x]
	}
	px := func(i int) color.NRGBA { return src.NRGBAAt(c.Min.X+i%w, c.Min.Y+i/w) }
	for i := range mat {
		mat[i] = classify(px(i))
	}

	// A cabeça é a maior mancha de cabelo.
	hair := largest(mat, w, h, mHair)
	hx, hy := float64(hair.Min.X+hair.Max.X)/2, float64(hair.Min.Y+hair.Max.Y)/2
	sin, cos := math.Sincos(-turn.old * math.Pi / 180)
	for i, m := range mat {
		dx, dy := float64(i%w)-hx, float64(i/w)-hy
		u, t := dx*cos-dy*sin, dx*sin+dy*cos // posição com a cabeça "em pé"
		d := math.Hypot(dx, dy)
		if m == mHair && d >= 38 {
			m, mat[i] = mJacket, mJacket // mancha avermelhada na roupa ou na bota
		}
		switch {
		case m == mHair:
			mat[i] = mHead
		case (m == mSkin || m == mShirt || m == mJacket) && u > -10 && u < 18 && t > -4 && t < 19.5-max(0, 4-u)*0.8:
			mat[i] = mHead // rosto
		case m == mJacket && t < 2 && d < 26:
			mat[i] = mHead // borda borrada do cabelo
		case m == mJacket && (t > 66 || d > 76 && (t > 30 || turn.old != 0)):
			mat[i] = mBoots // marrom longe da cabeça é bota
		case m == mPants && d < 34:
			mat[i] = mShirt // azul perto da cabeça é faixa da mão
		}
	}
	// Sujeira e remendos: cada pixel segue a maioria dos vizinhos.
	for range 3 {
		prev := append([]part(nil), mat...)
		for i, m := range prev {
			if m != mJacket && m != mShirt && m != mPants && m != mBoots {
				continue
			}
			var n [mHead + 1]int
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					if x, y := i%w+dx, i/w+dy; x >= 0 && y >= 0 && x < w && y < h {
						n[prev[y*w+x]]++
					}
				}
			}
			// Pontinho de "jaqueta" cercado de pele é sombra entre os dedos.
			if hands := n[mSkin] + n[mShirt]; m == mJacket && n[mSkin] > 0 && hands > n[mJacket] {
				mat[i] = mSkin
				continue
			}
			for _, k := range []part{mJacket, mShirt, mPants, mBoots} {
				if n[k] > 2*n[m] && n[k] >= 8 {
					m = k
				}
			}
			mat[i] = m
		}
	}
	bright := func(i int) int { c := px(i); return int(max(c.R, c.G, c.B)) }
	absorb(mat, w, h, 40, bright)
	// O contorno pertence ao material mais próximo: o da cabeça some com ela.
	owner := nearest(mat, w, h)
	for i, m := range mat {
		if m == mDark && owner[i] == mHead {
			mat[i] = mHead
		}
	}

	// Some com fiapos soltos que sobraram em volta da cabeça.
	dropSpecks(mat, w, h)

	set := func(x, y int, col color.NRGBA) { out.SetNRGBA(c.Min.X+x, c.Min.Y+y, col) }
	ink := color.NRGBA{12, 8, 10, 255}
	for i, m := range mat {
		x, y := i%w, i/w
		if m == mNone || m == mHead {
			continue
		}
		p := px(i)
		l := (0.35*float64(p.R) + 0.5*float64(p.G) + 0.15*float64(p.B)) / 255
		col := color.NRGBA{p.R, p.G, p.B, 255}
		tint := func(r ramp, t float64) {
			if len(r) > 1 {
				col = r.at(t)
			}
		}
		switch m {
		case mSkin:
			tint(v.skin, (l-0.15)*1.25)
		case mJacket:
			tint(v.jacket, (l-0.08)*2.1)
		case mShirt:
			tint(v.shirt, (l-0.2)*1.3)
		case mPants:
			tint(v.pants, (l-0.1)*2.0)
		case mBoots:
			tint(v.boots, (l-0.08)*2.6)
		case mDark:
			col = color.NRGBA{p.R / 2, p.G / 2, p.B / 2, 255}
		}
		// Onde a cabeça foi apagada, o corpo ganha contorno de novo.
		for _, d := range around {
			if at(x+d[0], y+d[1]) == mHead {
				col = ink
			}
		}
		set(x, y, col)
	}

	// Cola a cabeça nova. sx/sy desfazem o alargamento do corpo, para o rosto
	// não ficar esticado. Ela pode sair um pouco do retângulo do quadro.
	ang := turn.new * math.Pi / 180
	sin, cos = math.Sincos(-ang)
	neck := 15.0 // a cabeça encolhe em direção ao pescoço, não ao centro
	nx, ny := hx-neck*math.Sin(ang), hy+neck*math.Cos(ang)
	for y := -30; y < h+30; y++ {
		for x := -30; x < w+30; x++ {
			dx, dy := (float64(x)-nx)/(v.headScale*sx), (float64(y)-ny)/(v.headScale*sy)
			p := image.Pt(int(math.Floor(v.headX+dx*cos-dy*sin+0.5)), int(math.Floor(v.headY+neck+dx*sin+dy*cos+0.5)))
			if p.In(head.Bounds()) && solid(head, p.X, p.Y) && image.Pt(c.Min.X+x, c.Min.Y+y).In(out.Bounds()) {
				set(x, y, head.NRGBAAt(p.X, p.Y))
			}
		}
	}
}

// classify separa os materiais da arte do Dante pela cor.
func classify(c color.NRGBA) part {
	if c.A < 128 {
		return mNone
	}
	r, g, b := float64(c.R), float64(c.G), float64(c.B)
	hi, lo := max(r, g, b), min(r, g, b)
	sat := (hi - lo) / max(hi, 1)
	switch {
	case hi < 46:
		return mDark
	case r == hi && sat > 0.58 && math.Abs(g-b) < 0.22*(hi-lo)+4:
		return mHair
	case b == hi && sat > 0.3:
		return mPants
	case hi > 125 && sat < 0.26, b == hi && hi > 110:
		return mShirt
	case r == hi && hi > 150 && g >= b, r == hi && hi > 112 && sat > 0.5 && g > b:
		return mSkin
	}
	return mJacket
}

var around = [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}

// blobs separa a imagem em manchas contínuas; same diz se dois pixels vizinhos se juntam.
func blobs(mat []part, w, h int, same func(a, b part) bool) (list [][]int) {
	seen := make([]bool, len(mat))
	for s := range mat {
		if seen[s] || mat[s] == mNone {
			continue
		}
		seen[s] = true
		blob := []int{s}
		for k := 0; k < len(blob); k++ {
			i := blob[k]
			for _, d := range around {
				x, y := i%w+d[0], i/w+d[1]
				if j := y*w + x; x >= 0 && y >= 0 && x < w && y < h && !seen[j] && mat[j] != mNone && same(mat[i], mat[j]) {
					seen[j] = true
					blob = append(blob, j)
				}
			}
		}
		list = append(list, blob)
	}
	return list
}

func sameMaterial(a, b part) bool { return a == b }

// largest devolve a caixa da maior mancha contínua de um material.
func largest(mat []part, w, h int, m part) (best image.Rectangle) {
	size := 0
	for _, blob := range blobs(mat, w, h, sameMaterial) {
		if mat[blob[0]] != m || len(blob) <= size {
			continue
		}
		size, best = len(blob), image.Rectangle{}
		for _, i := range blob {
			best = best.Union(image.Rect(i%w, i/w, i%w+1, i/w+1))
		}
	}
	return best
}

// absorb troca manchas pequenas pelo material que mais encosta nelas.
// Pele e faixa formam a mão, então contam como uma mancha só; se ela tem
// brilhos claros é mesmo uma mão e fica; se não, é só um reflexo alaranjado na roupa.
func absorb(mat []part, w, h, small int, bright func(i int) int) {
	hand := func(m part) bool { return m == mSkin || m == mShirt }
	for _, blob := range blobs(mat, w, h, func(a, b part) bool { return a == b || hand(a) && hand(b) }) {
		m, limit := mat[blob[0]], small
		if hand(m) {
			light := 0
			for _, i := range blob {
				if bright(i) > 185 {
					light++
				}
			}
			if light*7 > len(blob) && len(blob) > 12 {
				continue
			}
			limit = 160
		}
		if len(blob) >= limit || m == mDark || m == mHead {
			continue
		}
		var n [mHead + 1]int
		for _, i := range blob {
			for _, d := range around {
				x, y := i%w+d[0], i/w+d[1]
				if x >= 0 && y >= 0 && x < w && y < h {
					n[mat[y*w+x]]++
				}
			}
		}
		best := m
		n[m] = 0
		if hand(m) {
			n[mSkin], n[mShirt] = 0, 0
		}
		for k := mSkin; k <= mBoots; k++ {
			if n[k] > n[best] {
				best = k
			}
		}
		// Só quando o vizinho envolve boa parte da mancha (dedo cercado de contorno fica).
		if n[best]*3 > n[mDark]+n[mNone] {
			for _, i := range blob {
				mat[i] = best
			}
		}
	}
}

// dropSpecks apaga tudo que, sem a cabeça, ficou solto do corpo.
func dropSpecks(mat []part, w, h int) {
	for _, blob := range blobs(mat, w, h, func(a, b part) bool { return (a == mHead) == (b == mHead) }) {
		if mat[blob[0]] != mHead && len(blob) < 60 {
			for _, i := range blob {
				mat[i] = mHead
			}
		}
	}
}

// nearest diz, para cada pixel de contorno, qual material colorido está mais perto.
func nearest(mat []part, w, h int) []part {
	own := make([]part, len(mat))
	var queue []int
	for i, m := range mat {
		if m != mNone && m != mDark {
			own[i] = m
			queue = append(queue, i)
		}
	}
	for len(queue) > 0 {
		i := queue[0]
		queue = queue[1:]
		for _, d := range around {
			x, y := i%w+d[0], i/w+d[1]
			if x >= 0 && y >= 0 && x < w && y < h && own[y*w+x] == mNone && mat[y*w+x] == mDark {
				own[y*w+x] = own[i]
				queue = append(queue, y*w+x)
			}
		}
	}
	return own
}
