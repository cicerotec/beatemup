package main

import (
	"fmt"
	"math/rand"
	"path"
)

type EnemyKind int

const (
	Punk  EnemyKind = iota // rápido e fraco
	Brute                  // lento, aguenta mais e derruba
)

// Pasta de cada tipo em assets/enemies. Para criar um inimigo novo: nova
// constante acima + entrada aqui + pasta com enemy.json e sheet.png.
var enemyIDs = map[EnemyKind]string{
	Punk:  "punk",
	Brute: "brute",
}

// EnemyDef = tudo que define um tipo de inimigo (vem do enemy.json).
type EnemyDef struct {
	ID            string     `json:"-"`
	Name          string     `json:"name"`
	HP            int        `json:"hp"`
	Speed         float64    `json:"speed"`
	Poise         int        `json:"poise"`
	Width         float64    `json:"width"`
	Height        float64    `json:"height"`
	Score         int        `json:"score"`
	HoverDistance float64    `json:"hoverDistance"` // distância que mantém do jogador enquanto espera a vez
	Attack        *AttackDef `json:"attack"`
	Sprite        SpriteDef  `json:"sprite"`

	Sheet *SpriteSheet `json:"-"`
}

// Animações que todo inimigo precisa ter (além da do ataque). Inimigo não pula.
var enemyAnims = []string{"idle", "walk", "hurt", "knockdown", "down", "getup"}

func LoadEnemies() (map[EnemyKind]*EnemyDef, error) {
	defs := map[EnemyKind]*EnemyDef{}
	for kind, id := range enemyIDs {
		d, err := loadEnemy(id)
		if err != nil {
			return nil, fmt.Errorf("inimigo %q: %w", id, err)
		}
		defs[kind] = d
	}
	return defs, nil
}

func loadEnemy(id string) (*EnemyDef, error) {
	dir := path.Join("assets", "enemies", id)
	d := &EnemyDef{ID: id}
	if err := readJSON(path.Join(dir, "enemy.json"), d); err != nil {
		return nil, err
	}
	if d.Attack == nil {
		return nil, fmt.Errorf("precisa de \"attack\"")
	}
	var err error
	d.Sheet, err = loadSheet(dir, d.Sprite, append(enemyAnims, d.Attack.Anim))
	return d, err
}

type Enemy struct {
	*Fighter
	def      *EnemyDef
	HasToken bool // "ficha" de ataque: só 2 inimigos atacam por vez
	Cooldown int
	HoverY   float64
	Removed  bool
}

func NewEnemy(def *EnemyDef, x, y float64) *Enemy {
	return &Enemy{
		def: def, HoverY: y, Cooldown: 40 + rand.Intn(60),
		Fighter: &Fighter{
			Name: def.Name, X: x, Y: y, Facing: -1,
			HP: def.HP, MaxHP: def.HP, W: def.Width, H: def.Height, Poise: def.Poise,
			Sheet: def.Sheet,
		},
	}
}

// telegraphing = está preparando o golpe (o jogador tem tempo de reagir).
func (e *Enemy) telegraphing() bool {
	return e.State == StAttack && e.Atk != nil && e.AtkTimer < e.Atk.Startup
}

func (e *Enemy) update(g *Game) {
	f := e.Fighter
	p := g.player.Fighter
	if e.Cooldown > 0 {
		e.Cooldown--
	}

	switch f.State {
	case StIdle, StWalk:
		side := sign(f.X - p.X) // de que lado do jogador eu estou
		var tx, ty float64
		if e.HasToken && p.alive() {
			// Vai para a frente do jogador, na mesma linha.
			tx, ty = p.X+side*(e.def.Attack.Reach-4), p.Y
		} else {
			// Fica rondando a uma distância segura.
			if f.Timer%90 == 0 {
				e.HoverY = streetTop + rand.Float64()*(streetBottom-streetTop)
			}
			tx, ty = p.X+side*e.def.HoverDistance, e.HoverY
		}
		dx, dy := tx-f.X, ty-f.Y
		moving := false
		if abs(dx) > 3 {
			f.X += sign(dx) * e.def.Speed
			moving = true
		}
		if abs(dy) > 2 {
			f.Y += sign(dy) * e.def.Speed * 0.4
			moving = true
		}
		f.Facing = -side
		if moving && f.State != StWalk {
			f.State = StWalk
		} else if !moving && f.State != StIdle {
			f.State = StIdle
		}
		if e.HasToken && abs(dx) < 8 && abs(f.Y-p.Y) < 8 && p.vulnerable() {
			f.startAttack(e.def.Attack)
			g.audio.Play(SfxWarn) // aviso sonoro junto com o "!"
		}
	case StHurt, StKnockdown:
		if e.HasToken {
			e.HasToken = false
			e.Cooldown = 40
		}
	}

	wasAttacking := f.State == StAttack
	f.tick()
	if wasAttacking && f.State != StAttack {
		e.HasToken = false
		e.Cooldown = 50 + rand.Intn(70)
	}

	f.Y = clamp(f.Y, streetTop, streetBottom)
	if f.State == StDead && f.Timer > 40 {
		e.Removed = true
	}
}
