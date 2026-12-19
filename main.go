// Protótipo de beat 'em up (belt scroller) em Go + Ebitengine.
//
// Rodar:  go mod tidy && go run .
// Controles: setas/WASD = mover, Z/J = soco (combo), X/K/Espaço = pulo (soco no ar = voadora),
// R = volta para a escolha de personagem, M = liga/desliga o som, Esc = sair
// Sprites provisórios: go run ./cmd/gensprites   (veja sprite.go)
// Sons provisórios:    go run ./cmd/gensounds    (veja audio.go)
package main

import (
	"log"
	"math/rand"
	"sort"

	"github.com/hajimehoshi/ebiten/v2"
)

const (
	screenW      = 480 // resolução interna (16:9); a janela amplia 2x e pode ser redimensionada
	screenH      = 270
	streetTop    = 175.0 // faixa da rua onde dá para andar (profundidade)
	streetBottom = 262.0
	levelWidth   = 3150.0
)

// Wave = uma "onda" de inimigos. A câmera trava até todos caírem.
type Spawn struct {
	Kind      EnemyKind
	FromRight bool
	Y         float64
}

type Wave struct {
	CamX   float64
	Spawns []Spawn
}

var waves = []Wave{
	{0, []Spawn{{Punk, true, 197}, {Punk, true, 246}}},
	{780, []Spawn{{Punk, true, 186}, {Punk, false, 229}, {Punk, true, 257}}},
	{1665, []Spawn{{Brute, true, 218}, {Punk, false, 191}, {Punk, true, 251}}},
	{levelWidth - screenW, []Spawn{{Brute, true, 197}, {Brute, false, 246}, {Punk, true, 224}, {Punk, false, 186}}},
}

type scene int

const (
	sceneSelect scene = iota // escolha de personagem
	scenePlay                // fase
)

type Game struct {
	chars     []*CharacterDef
	enemyDefs map[EnemyKind]*EnemyDef
	audio     *Audio
	sel       int // personagem selecionado
	scene     scene

	player     *Player
	enemies    []*Enemy
	camX       float64
	waveIdx    int
	waveActive bool
	hitstop    int // congela o jogo alguns frames no impacto
	shake      int
	frame      int
	score      int
	lastHit    *Enemy // barra de vida do último inimigo atingido
	gameOver   bool   // já tocou o som de game over
}

func NewGame(chars []*CharacterDef, enemyDefs map[EnemyKind]*EnemyDef, au *Audio) *Game {
	return &Game{chars: chars, enemyDefs: enemyDefs, audio: au, scene: sceneSelect}
}

// startStage zera a fase e começa com o personagem escolhido.
func (g *Game) startStage() {
	*g = Game{
		chars: g.chars, enemyDefs: g.enemyDefs, audio: g.audio, sel: g.sel, frame: g.frame,
		scene:  scenePlay,
		player: NewPlayer(g.chars[g.sel]),
	}
}

func (g *Game) Update() error {
	g.frame++
	// Música de fundo: só dizemos QUAL deve tocar; PlayMusic ignora se já é ela.
	defer func() { g.audio.PlayMusic(g.musicFor()) }()

	// Esc fecha o jogo em qualquer tela (ebiten.Termination encerra o RunGame sem erro).
	if keyJust(ebiten.KeyEscape) {
		return ebiten.Termination
	}
	if keyJust(ebiten.KeyM) {
		g.audio.ToggleMute()
	}
	if g.scene == sceneSelect {
		g.updateSelect()
		return nil
	}
	// R abandona a partida e volta para a escolha de personagem.
	if keyJust(ebiten.KeyR) {
		g.scene = sceneSelect
		return nil
	}
	if g.shake > 0 {
		g.shake--
	}
	// O teclado é lido ANTES do hitstop: apertos durante o congelamento
	// ficam guardados no buffer em vez de se perderem.
	g.player.input.poll()
	if g.hitstop > 0 {
		g.hitstop--
		return nil
	}

	p := g.player
	if p.State == StDead && keyJust(ebiten.KeyEnter) {
		g.scene = sceneSelect
		return nil
	}

	g.updateCamera()
	p.update(g)
	g.assignTokens()
	for _, e := range g.enemies {
		e.update(g)
	}
	g.separateEnemies()
	g.resolveHits()
	g.landingSounds()

	// Remove inimigos que já sumiram.
	alive := g.enemies[:0]
	for _, e := range g.enemies {
		if !e.Removed {
			alive = append(alive, e)
		}
	}
	g.enemies = alive
	return nil
}

// musicFor diz qual música combina com o momento ("" = silêncio).
func (g *Game) musicFor() string {
	switch {
	case g.scene == sceneSelect:
		return MusicSelect
	case g.player.State == StDead, g.waveIdx >= len(waves):
		return "" // game over / fase concluída: a música para e entra a vinheta
	}
	return MusicStage
}

// landingSounds: "tum" de quem caiu no chão neste tick, e game over.
func (g *Game) landingSounds() {
	if g.player.Landed {
		g.audio.Play(SfxThud)
	}
	for _, e := range g.enemies {
		if e.Landed {
			g.audio.Play(SfxThud)
		}
	}
	if g.player.State == StDead && !g.gameOver {
		g.gameOver = true
		g.audio.Play(SfxGameOver)
	}
}

func (g *Game) updateCamera() {
	if g.waveActive {
		if len(g.enemies) == 0 {
			g.waveActive = false
			g.waveIdx++
			if g.waveIdx < len(waves) {
				g.audio.Play(SfxGo)
			} else {
				g.audio.Play(SfxStageClear)
			}
		}
		return
	}
	// Segue o jogador, mas nunca volta (igual ao Final Fight).
	target := clamp(g.player.X-screenW*0.45, 0, levelWidth-screenW)
	if target > g.camX {
		g.camX += (target - g.camX) * 0.15
	}
	if g.waveIdx < len(waves) && g.camX >= waves[g.waveIdx].CamX-0.5 {
		w := waves[g.waveIdx]
		g.camX = w.CamX
		g.waveActive = true
		for _, s := range w.Spawns {
			x := g.camX - 60
			if s.FromRight {
				x = g.camX + screenW + 60
			}
			g.enemies = append(g.enemies, NewEnemy(g.enemyDefs[s.Kind], x, s.Y))
		}
	}
}

// assignTokens: no máximo 2 inimigos atacam ao mesmo tempo; os outros rondam.
func (g *Game) assignTokens() {
	const maxAttackers = 2
	n := 0
	var candidates []*Enemy
	for _, e := range g.enemies {
		if e.HasToken {
			n++
		} else if e.Cooldown == 0 && (e.State == StIdle || e.State == StWalk) {
			candidates = append(candidates, e)
		}
	}
	px := g.player.X
	sort.Slice(candidates, func(i, j int) bool {
		return abs(candidates[i].X-px) < abs(candidates[j].X-px)
	})
	for _, e := range candidates {
		if n >= maxAttackers {
			break
		}
		e.HasToken = true
		n++
	}
}

// Evita que inimigos fiquem empilhados no mesmo pixel.
func (g *Game) separateEnemies() {
	for i, a := range g.enemies {
		for _, b := range g.enemies[i+1:] {
			if abs(a.X-b.X) < 30 && abs(a.Y-b.Y) < 8 {
				d := sign(a.X-b.X) * 0.5
				if a.X == b.X {
					d = rand.Float64() - 0.5
				}
				a.X += d
				b.X -= d
			}
		}
	}
}

func (g *Game) resolveHits() {
	p := g.player
	for _, e := range g.enemies {
		if hit, ko := tryHit(p.Fighter, e.Fighter); hit {
			p.lastHit = true
			p.payCost()
			g.lastHit = e
			g.score += p.Atk.Damage * 10
			g.hitstop, g.shake = 4, 3
			if ko {
				g.hitstop, g.shake = 7, 8
			}
			switch {
			case !e.alive():
				g.score += e.def.Score
				g.audio.Play(SfxKO)
			case ko:
				g.audio.Play(SfxHitHeavy)
			default:
				g.audio.Play(SfxHit)
			}
		}
	}
	for _, e := range g.enemies {
		if hit, ko := tryHit(e.Fighter, p.Fighter); hit {
			g.hitstop, g.shake = 5, 5
			g.audio.Play(SfxHurt)
			if ko {
				g.hitstop, g.shake = 8, 10
				g.audio.Play(SfxHitHeavy)
			}
		}
	}
}

func (g *Game) Layout(_, _ int) (int, int) { return screenW, screenH }

func main() {
	chars, err := LoadCharacters()
	if err != nil {
		log.Fatal(err)
	}
	enemyDefs, err := LoadEnemies()
	if err != nil {
		log.Fatal(err)
	}
	ebiten.SetWindowSize(screenW*2, screenH*2)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetWindowTitle("Beat 'em up — protótipo")
	au, err := LoadAudio()
	if err != nil {
		log.Fatal(err)
	}
	if err := ebiten.RunGame(NewGame(chars, enemyDefs, au)); err != nil {
		log.Fatal(err)
	}
}
