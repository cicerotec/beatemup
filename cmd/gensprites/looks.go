package main

import "image/color"

// look = o visual de um personagem. Medidas em PIXELS do sprite final
// (o esqueleto é escalado por skeletonScale * scale).
type look struct {
	scale                             float64 // tamanho do corpo (1 = ~80px de altura)
	headR, armR, legR, waistR, chestR float64 // espessuras

	skin, hair, shirt, pants, shoes, accent color.RGBA

	jacket    bool // jaqueta aberta por cima da camisa
	jacketCol color.RGBA
	sleeves   string     // none | short | long | rolled
	sleeveCol color.RGBA // (se vazio: cor da camisa / jaqueta)
	hands     color.RGBA // luva/bandagem (se vazio: pele)
	handsLen  float64    // quanto do antebraço a luva/bandagem cobre (0 a 1)
	bootLen   float64    // altura do cano da bota (0 a 1 da canela)
	hasBelt   bool
	belt      color.RGBA
	hasTie    bool
	tie       color.RGBA
	shinySkin bool // pele com brilho (careca, braços musculosos)

	hairStyle string // ponytail | bald | mohawk | buzz  (cabeça gerada)
	facial    string // stubble | beard | ""
	facialCol color.RGBA

	// Cabeça desenhada à mão (substitui a gerada).
	headMap     []string
	headPal     map[byte]color.RGBA
	headCenter  pt  // pixel do desenho que fica no ponto "cabeça" do esqueleto
	bandanaKnot *pt // nó da bandana, no desenho (as pontas são geradas e balançam)

	finisher string // uppercut | kick | hammer (pose do 3º golpe)
	attackAs string // inimigos: qual pose usar na animação "attack"
}

// ─── Cabeça do Dante, pixel a pixel ─────────────────────────────────────────
//
// Olhando para a direita. Cada letra é um pixel; a legenda está em dantePal.
// Experimente: mude uma letra, rode `go run ./cmd/gensprites -only dante -force`
// e veja no jogo.
var danteHead = []string{
	".....KKKKK.....",
	"...KKhHHHjKK...",
	"..KhHHHHHHjjK..",
	".KrRRRRRRRRRqK.",
	".KrrRRRRRRRRRK.",
	"KhhhHHSSSSStSK.",
	"KhHhHSSSShhSSK.",
	"KhHhsSSSSweSSK.",
	".KhsKsSSSSSSStK",
	".KhssSSSSSSSSSK",
	"..KhssSSSSSSsK.",
	"..KhsbbSSSSmSK.",
	"...KsbbbbbbbK..",
	"....KsbbbbKK...",
	"....KsssK......",
}

var dantePal = map[byte]color.RGBA{
	'K': handOutline,        // contorno
	'h': rgb(62, 24, 18),    // cabelo: sombra
	'H': rgb(112, 46, 32),   // cabelo
	'j': rgb(158, 76, 48),   // cabelo: luz
	'r': rgb(128, 18, 24),   // bandana: sombra
	'R': rgb(200, 36, 40),   // bandana
	'q': rgb(242, 98, 84),   // bandana: luz
	's': rgb(178, 116, 86),  // pele: sombra
	'S': rgb(222, 170, 130), // pele
	't': rgb(242, 202, 166), // pele: luz
	'b': rgb(170, 124, 98),  // barba por fazer
	'e': rgb(24, 18, 22),    // pupila
	'w': rgb(240, 236, 228), // branco do olho
	'm': rgb(140, 70, 60),   // boca
}

var looks = map[string]look{
	// Brigão de rua: jaqueta de couro aberta, camiseta branca, jeans, botas, bandana.
	"dante": {
		scale: 1.0, armR: 3.4, legR: 4.4, waistR: 6.8, chestR: 9.2,
		skin: rgb(222, 170, 130), hair: rgb(112, 46, 32), shirt: rgb(232, 232, 228),
		pants: rgb(44, 58, 104), shoes: rgb(86, 56, 36), accent: rgb(200, 36, 40),
		jacket: true, jacketCol: rgb(98, 62, 42), sleeves: "long", bootLen: 0.4,
		hasBelt: true, belt: rgb(36, 28, 24),
		headMap: danteHead, headPal: dantePal, headCenter: pt{7.5, 7}, bandanaKnot: &pt{1.5, 4},
		finisher: "uppercut",
	},
	"nina": {
		scale: 0.93, headR: 7.2, armR: 2.6, legR: 3.5, waistR: 5.4, chestR: 7.2,
		skin: rgb(200, 140, 100), hair: rgb(35, 22, 45), shirt: rgb(150, 60, 190),
		pants: rgb(40, 35, 52), shoes: rgb(235, 235, 235), accent: rgb(250, 200, 60),
		sleeves: "none", bootLen: 0.22, hairStyle: "ponytail",
		hands: rgb(250, 200, 60), handsLen: 0.12,
		finisher: "kick",
	},
	"tito": {
		scale: 1.12, headR: 8.8, armR: 5, legR: 5.8, waistR: 10, chestR: 13.5,
		skin: rgb(180, 120, 90), hair: rgb(70, 45, 30), shirt: rgb(60, 140, 80),
		pants: rgb(58, 58, 92), shoes: rgb(34, 32, 32), accent: rgb(200, 160, 40),
		sleeves: "none", bootLen: 0.4, hasBelt: true, belt: rgb(48, 34, 24), shinySkin: true,
		hairStyle: "bald", facial: "beard", facialCol: rgb(70, 45, 30),
		finisher: "hammer",
	},

	// Inimigos
	"punk": {
		scale: 0.92, headR: 7.4, armR: 2.9, legR: 3.7, waistR: 5.6, chestR: 7.6,
		skin: rgb(225, 175, 140), hair: rgb(60, 200, 90), shirt: rgb(220, 218, 214),
		pants: rgb(170, 40, 50), shoes: rgb(34, 30, 34), accent: rgb(200, 200, 210),
		jacket: true, jacketCol: rgb(44, 42, 52), sleeves: "long", bootLen: 0.45,
		hasBelt: true, belt: rgb(22, 22, 24),
		hairStyle: "mohawk", attackAs: "jab",
	},
	"brute": {
		scale: 1.12, headR: 9, armR: 5.2, legR: 6, waistR: 10.5, chestR: 14,
		skin: rgb(205, 150, 115), hair: rgb(40, 32, 30), shirt: rgb(120, 70, 170),
		pants: rgb(48, 44, 58), shoes: rgb(80, 55, 35), accent: rgb(220, 220, 220),
		sleeves: "none", bootLen: 0.45, hasBelt: true, belt: rgb(30, 25, 25), shinySkin: true,
		hairStyle: "buzz", facial: "stubble", facialCol: rgb(60, 45, 40),
		finisher: "hammer", attackAs: "finisher",
	},
}
