package main

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

type Player struct {
	*Fighter
	def         *CharacterDef // personagem escolhido (golpes, velocidade, sprites)
	comboIdx    int           // próximo golpe do combo
	comboWindow int           // frames para emendar o próximo golpe
	lastHit     bool          // o último golpe acertou? (combo só continua se acertar, como no Final Fight)
	buffered    bool          // apertou soco durante o golpe atual
	input       inputBuffer
}

// inputBuffer guarda cada aperto de botão por alguns frames, até ser usado.
//
// Sem isso, um aperto feito durante o hitstop (quando o jogo está congelado
// e o player não é atualizado) simplesmente some — e é exatamente nessa hora
// que o jogador aperta para emendar o combo. É também o que deixa o controle
// "tolerante": apertar um pouquinho antes de poder agir ainda conta.
type inputBuffer struct {
	atk, jump int // frames que o aperto ainda vale (0 = nada guardado)
}

const bufferFrames = 6 // ~0,1s de tolerância (contando só frames não congelados)

// poll lê o teclado. Chamado TODO frame, inclusive durante o hitstop.
func (b *inputBuffer) poll() {
	if keyJust(ebiten.KeyZ, ebiten.KeyJ) {
		b.atk = bufferFrames
	}
	if keyJust(ebiten.KeyX, ebiten.KeyK, ebiten.KeySpace) {
		b.jump = bufferFrames
	}
}

// tick envelhece os apertos guardados. Só roda em frames NÃO congelados,
// então o hitstop não consome a tolerância.
func (b *inputBuffer) tick() {
	b.atk = max(0, b.atk-1)
	b.jump = max(0, b.jump-1)
}

func NewPlayer(def *CharacterDef) *Player {
	return &Player{def: def, Fighter: &Fighter{
		Name: def.Name, X: 60, Y: 190, Facing: 1,
		HP: def.HP, MaxHP: def.HP, W: def.Width, H: def.Height, Poise: def.Poise,
		Sheet: def.Sheet,
	}}
}

func keyDown(keys ...ebiten.Key) bool {
	for _, k := range keys {
		if ebiten.IsKeyPressed(k) {
			return true
		}
	}
	return false
}

func keyJust(keys ...ebiten.Key) bool {
	for _, k := range keys {
		if inpututil.IsKeyJustPressed(k) {
			return true
		}
	}
	return false
}

func (p *Player) startCombo(g *Game) {
	g.audio.Play(SfxSwing)
	idx := 0
	if p.comboWindow > 0 && p.lastHit {
		idx = p.comboIdx
	}
	p.startAttack(p.def.Combo[idx])
	p.comboIdx = (idx + 1) % len(p.def.Combo)
	p.lastHit = false
	p.buffered = false
	p.comboWindow = 0
}

func (p *Player) update(g *Game) {
	f := p.Fighter
	atk := p.input.atk > 0
	jump := p.input.jump > 0
	defer p.input.tick()

	var dx, dy float64
	if keyDown(ebiten.KeyArrowLeft, ebiten.KeyA) {
		dx--
	}
	if keyDown(ebiten.KeyArrowRight, ebiten.KeyD) {
		dx++
	}
	if keyDown(ebiten.KeyArrowUp, ebiten.KeyW) {
		dy--
	}
	if keyDown(ebiten.KeyArrowDown, ebiten.KeyS) {
		dy++
	}

	if p.comboWindow > 0 {
		p.comboWindow--
	}

	switch f.State {
	case StIdle, StWalk:
		switch {
		case atk:
			p.input.atk = 0 // consome o aperto
			p.startCombo(g)
		case jump:
			p.input.jump = 0
			g.audio.Play(SfxJump)
			f.VZ = p.def.JumpPower
			f.VX = dx * p.def.WalkSpeed
			f.setState(StJump)
		default:
			f.X += dx * p.def.WalkSpeed
			f.Y += dy * p.def.WalkSpeed * 0.4 // a profundidade da rua é estreita: anda mais devagar em Y
			if dx != 0 {
				f.Facing = dx
			}
			if dx != 0 || dy != 0 {
				if f.State != StWalk {
					f.setState(StWalk)
				}
			} else if f.State != StIdle {
				f.setState(StIdle)
			}
		}
	case StJump:
		if atk && f.Atk == nil {
			p.input.atk = 0
			g.audio.Play(SfxSwing)
			f.startAttack(p.def.JumpAttack)
		}
	case StAttack:
		if atk {
			p.input.atk = 0
			p.buffered = true
		}
		// Cancelamento: se acertou e já passou dos frames ativos, emenda o próximo golpe.
		if p.buffered && p.lastHit && p.comboIdx != 0 && f.AtkTimer >= f.Atk.Startup+f.Atk.Active {
			p.comboWindow = 1
			p.startCombo(g)
		}
	}

	wasAttacking := f.State == StAttack
	f.tick()
	if wasAttacking && f.State != StAttack {
		p.comboWindow = 20 // janela curta para emendar
	}

	// Limites: a rua (Y) e a câmera (X) — no Final Fight não dá pra voltar.
	f.Y = clamp(f.Y, streetTop, streetBottom)
	// Deitado o corpo se estende para trás dos pés: margem maior para não sair da tela.
	margin := 20.0
	switch f.State {
	case StKnockdown, StDown, StGetup, StDead:
		margin = 56
	}
	f.X = clamp(f.X, g.camX+margin, g.camX+screenW-margin)
}
