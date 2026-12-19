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
	atk, jump, special int // frames que o aperto ainda vale (0 = nada guardado)

	sinceAtk, sinceJump int // frames desde o último aperto de cada botão
}

const (
	bufferFrames = 6 // ~0,1s de tolerância (contando só frames não congelados)

	// Ninguém aperta dois botões no mesmíssimo frame: soco e pulo com até
	// chordFrames de diferença contam como "juntos".
	chordFrames = 5
	// O pulo espera um tiquinho antes de sair do chão, para dar tempo de o
	// soco chegar e virar especial. Curto o bastante para não ser sentido.
	jumpDelay = 3
)

// poll lê o teclado. Chamado TODO frame, inclusive durante o hitstop.
func (b *inputBuffer) poll() {
	b.press(keyJust(ebiten.KeyZ, ebiten.KeyJ), keyJust(ebiten.KeyX, ebiten.KeyK, ebiten.KeySpace))
}

// press registra os botões apertados neste frame (separado do teclado para poder testar).
func (b *inputBuffer) press(atk, jump bool) {
	b.sinceAtk++
	b.sinceJump++
	if atk {
		b.atk, b.sinceAtk = bufferFrames, 0
	}
	if jump {
		b.jump, b.sinceJump = bufferFrames, 0
	}
	if (atk && b.sinceJump <= chordFrames) || (jump && b.sinceAtk <= chordFrames) {
		b.special = bufferFrames
		b.atk, b.jump = 0, 0
		b.sinceAtk, b.sinceJump = chordFrames+1, chordFrames+1 // o par já foi usado
	}
}

// tick envelhece os apertos guardados. Só roda em frames NÃO congelados,
// então o hitstop não consome a tolerância.
func (b *inputBuffer) tick() {
	b.atk = max(0, b.atk-1)
	b.jump = max(0, b.jump-1)
	b.special = max(0, b.special-1)
}

func NewPlayer(def *CharacterDef) *Player {
	return &Player{def: def, Fighter: &Fighter{
		Name: def.Name, X: 60, Y: 190, Facing: 1,
		HP: def.HP, MaxHP: def.HP, W: def.Width, H: def.Height, Poise: def.Poise,
		Sheet: def.Sheet,
	}, input: inputBuffer{sinceAtk: chordFrames + 1, sinceJump: chordFrames + 1}}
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

// canSpecial: o especial gasta vida, então precisa sobrar pelo menos 1.
func (p *Player) canSpecial() bool { return p.HP > p.def.Special.Cost }

// startSpecial sai do chão parado, andando ou cancelando um soco.
func (p *Player) startSpecial(g *Game) {
	g.audio.Play(SfxSpin)
	p.input.special = 0
	p.startAttack(p.def.Special)
	p.comboIdx, p.comboWindow = 0, 0
	p.lastHit, p.buffered = false, false
}

// payCost desconta a vida do especial no PRIMEIRO inimigo acertado.
// Girar no vazio não custa nada, e acertar três custa o mesmo que acertar um.
func (p *Player) payCost() {
	if p.Atk != nil && p.Atk.Cost > 0 && len(p.hitSet) == 1 {
		p.HP = max(1, p.HP-p.Atk.Cost)
	}
}

func (p *Player) update(g *Game) {
	f := p.Fighter
	// No ar não existe especial (e sem vida também não): os dois botões viram
	// o golpe normal, para o aperto nunca ser ignorado.
	if p.input.special > 0 && (f.State == StJump || !p.canSpecial()) {
		p.input.special, p.input.atk = 0, bufferFrames
	}
	special := p.input.special > 0
	atk := p.input.atk > 0
	jump := p.input.jump > 0 && p.input.sinceJump >= jumpDelay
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
		case special:
			p.startSpecial(g)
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
		if special && f.Atk != p.def.Special {
			p.startSpecial(g) // escapa no meio de um combo
			break
		}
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
