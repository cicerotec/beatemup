package main

// State é o estado atual de um lutador (a "máquina de estados").
type State int

const (
	StIdle      State = iota // parado
	StWalk                   // andando
	StJump                   // no ar
	StAttack                 // golpe no chão
	StHurt                   // tomou dano (atordoado)
	StKnockdown              // voando depois de um golpe forte
	StDown                   // caído no chão
	StGetup                  // levantando (invulnerável)
	StDead                   // morto (pisca e some)
)

// AttackDef descreve um golpe em frames (o jogo roda a 60 frames por segundo).
//
//	Startup  = preparação (ainda não acerta)
//	Active   = frames em que o golpe acerta
//	Recovery = tempo vulnerável depois do golpe
type AttackDef struct {
	Name      string  `json:"name"`
	Anim      string  `json:"anim"` // animação do spritesheet usada por este golpe
	Startup   int     `json:"startup"`
	Active    int     `json:"active"`
	Recovery  int     `json:"recovery"`
	Reach     float64 `json:"reach"` // alcance à frente do corpo
	Damage    int     `json:"damage"`
	Knockdown bool    `json:"knockdown"` // derruba?
	Push      float64 `json:"push"`      // quanto empurra o alvo

	// Só para golpes giratórios (o especial):
	BothSides  bool    `json:"bothSides"`  // acerta na frente E atrás
	Invincible bool    `json:"invincible"` // não apanha até acabarem os frames ativos
	Cost       int     `json:"cost"`       // vida gasta, uma vez só, se acertar alguém
	Trail      float64 `json:"trail"`      // altura do rastro do giro (0 = sem rastro)
}

func (a *AttackDef) total() int { return a.Startup + a.Active + a.Recovery }

// Fighter é a base comum de jogador e inimigos.
//
// Coordenadas no estilo "belt scroll":
//
//	X = horizontal, Y = profundidade na rua (subir/descer), Z = altura do pulo.
type Fighter struct {
	Name          string
	X, Y, Z       float64
	VX, VZ        float64
	Facing        float64 // 1 = direita, -1 = esquerda
	State         State
	Timer         int // frames desde que entrou no estado atual
	HP, MaxHP     int
	W, H          float64
	Flash, Invuln int // frames de flash branco / invencibilidade
	Poise         int // quantos golpes seguidos aguenta antes de cair
	recentHits    int
	recentTimer   int
	Atk           *AttackDef
	AtkTimer      int
	hitSet        map[*Fighter]bool // quem já foi atingido por este golpe
	Sheet         *SpriteSheet      // gráficos e animações (obrigatório)
	Landed        bool              // caiu no chão NESTE tick (evento para som/efeitos)
}

const gravity = 0.65 // escalado junto com os sprites (pulo mais alto, mesmo tempo no ar)

func (f *Fighter) setState(s State) {
	f.State = s
	f.Timer = 0
}

func (f *Fighter) startAttack(a *AttackDef) {
	f.Atk = a
	f.AtkTimer = 0
	f.hitSet = map[*Fighter]bool{}
	if f.State != StJump {
		f.setState(StAttack)
	}
}

// isActive diz se o golpe atual está nos frames que acertam.
func (f *Fighter) isActive() bool {
	return f.Atk != nil && f.AtkTimer >= f.Atk.Startup && f.AtkTimer < f.Atk.Startup+f.Atk.Active
}

func (f *Fighter) vulnerable() bool {
	switch f.State {
	case StKnockdown, StDown, StGetup, StDead:
		return false
	}
	if f.Atk != nil && f.Atk.Invincible && f.AtkTimer < f.Atk.Startup+f.Atk.Active {
		return false // no meio do giro; a recuperação continua vulnerável
	}
	return f.Invuln == 0
}

func (f *Fighter) alive() bool { return f.HP > 0 }

// tick avança a física e as transições automáticas de estado. Chamado 1x por frame.
func (f *Fighter) tick() {
	f.Landed = false
	if f.Atk != nil {
		f.AtkTimer++
		if f.AtkTimer >= f.Atk.total() {
			f.Atk = nil
			if f.State == StAttack {
				f.setState(StIdle)
			}
		}
	}

	switch f.State {
	case StJump:
		f.X += f.VX
		f.Z += f.VZ
		f.VZ -= gravity
		if f.Z <= 0 {
			f.Z = 0
			f.Atk = nil
			f.setState(StIdle)
		}
	case StHurt:
		if f.Timer > 14 {
			f.setState(StIdle)
		}
	case StKnockdown:
		f.X += f.VX
		f.Z += f.VZ
		f.VZ -= gravity
		if f.Z <= 0 {
			f.Z = 0
			f.VX = 0
			f.Landed = true
			f.setState(StDown)
		}
	case StDown:
		if f.Timer > 40 {
			if f.HP <= 0 {
				f.setState(StDead)
			} else {
				f.setState(StGetup)
			}
		}
	case StGetup:
		if f.Timer > 16 {
			f.Invuln = 40
			f.setState(StIdle)
		}
	}

	if f.recentTimer > 0 {
		f.recentTimer--
		if f.recentTimer == 0 {
			f.recentHits = 0
		}
	}
	if f.Flash > 0 {
		f.Flash--
	}
	if f.Invuln > 0 {
		f.Invuln--
	}
	f.Timer++
}

// tryHit verifica se o golpe de "a" acerta "t". Retorna (acertou, derrubou).
func tryHit(a, t *Fighter) (bool, bool) {
	if !a.isActive() || a.hitSet[t] || !t.vulnerable() {
		return false, false
	}
	// Precisa estar quase na mesma linha de profundidade e altura.
	depth := 14.0
	if a.Atk.BothSides {
		depth = 22 // o giro varre um círculo, pega também quem está um pouco acima/abaixo
	}
	if abs(a.Y-t.Y) > depth || abs(a.Z-t.Z) > 44 {
		return false, false
	}
	// Hitbox do golpe (à frente do atacante) x hurtbox do corpo do alvo.
	x0, x1 := a.X, a.X+a.Atk.Reach
	dir := a.Facing // para onde o alvo é jogado
	switch {
	case a.Atk.BothSides:
		x0 = a.X - a.Atk.Reach
		dir = sign(t.X - a.X) // cada um voa para o seu lado
	case a.Facing < 0:
		x0, x1 = a.X-a.Atk.Reach, a.X
	}
	if x1 < t.X-t.W/2 || x0 > t.X+t.W/2 {
		return false, false
	}

	a.hitSet[t] = true
	t.HP -= a.Atk.Damage
	if t.HP < 0 {
		t.HP = 0
	}
	t.Flash = 6
	t.Atk = nil
	t.Facing = -dir
	t.recentHits++
	t.recentTimer = 60

	if a.Atk.Knockdown || t.HP <= 0 || t.recentHits >= t.Poise || t.State == StJump {
		t.recentHits = 0
		t.VX = dir * 4
		t.VZ = 8.3
		if t.Z < 1 {
			t.Z = 1
		}
		t.setState(StKnockdown)
		return true, true
	}
	t.X += dir * a.Atk.Push
	t.setState(StHurt)
	return true, false
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func sign(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
