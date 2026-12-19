package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"image/png"
	"path"

	"github.com/hajimehoshi/ebiten/v2"
)

// A pasta assets vai "dentro" do executável (go:embed): não precisa
// distribuir os arquivos separados. Depois de editar um PNG ou JSON,
// basta rodar `go run .` de novo.
//
//go:embed assets
var assets embed.FS

// Ordem em que aparecem na tela de seleção. Para criar um personagem novo:
// copie uma pasta em assets/characters, edite o JSON/PNG e adicione aqui.
var characterOrder = []string{"dante", "nina", "tito"}

// CharacterDef = tudo que define um personagem jogável (vem do character.json).
type CharacterDef struct {
	ID          string `json:"-"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Rating      struct {
		Power  int `json:"power"`
		Speed  int `json:"speed"`
		Health int `json:"health"`
	} `json:"rating"` // só para a tela de seleção (1 a 5)

	HP         int          `json:"hp"`
	WalkSpeed  float64      `json:"walkSpeed"`
	JumpPower  float64      `json:"jumpPower"`
	Poise      int          `json:"poise"`
	Width      float64      `json:"width"` // hurtbox (área que pode ser atingida)
	Height     float64      `json:"height"`
	Combo      []*AttackDef `json:"combo"`
	JumpAttack *AttackDef   `json:"jumpAttack"`
	Special    *AttackDef   `json:"special"` // soco + pulo juntos: limpa os dois lados
	Sprite     SpriteDef    `json:"sprite"`

	Sheet *SpriteSheet `json:"-"`
}

// Animações que todo personagem precisa ter (além das usadas pelos golpes).
var requiredAnims = []string{"idle", "walk", "jump", "hurt", "knockdown", "down", "getup"}

func LoadCharacters() ([]*CharacterDef, error) {
	var list []*CharacterDef
	for _, id := range characterOrder {
		c, err := loadCharacter(id)
		if err != nil {
			return nil, fmt.Errorf("personagem %q: %w", id, err)
		}
		list = append(list, c)
	}
	return list, nil
}

func loadCharacter(id string) (*CharacterDef, error) {
	dir := path.Join("assets", "characters", id)
	c := &CharacterDef{ID: id}
	if err := readJSON(path.Join(dir, "character.json"), c); err != nil {
		return nil, err
	}
	if len(c.Combo) == 0 || c.JumpAttack == nil || c.Special == nil {
		return nil, fmt.Errorf("precisa de \"combo\", \"jumpAttack\" e \"special\"")
	}
	anims := append([]string{}, requiredAnims...)
	for _, a := range append([]*AttackDef{c.JumpAttack, c.Special}, c.Combo...) {
		anims = append(anims, a.Anim)
	}
	var err error
	c.Sheet, err = loadSheet(dir, c.Sprite, anims)
	return c, err
}

// ─── Funções comuns a personagens e inimigos ───────────────────────────────

// readJSON lê um arquivo de assets recusando campos desconhecidos
// (pega erros de digitação no JSON, como "frameTim").
func readJSON(file string, v any) error {
	data, err := assets.ReadFile(file)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("%s: %w", path.Base(file), err)
	}
	return nil
}

// loadSheet carrega o PNG do spritesheet e confere se tem as animações pedidas.
func loadSheet(dir string, s SpriteDef, anims []string) (*SpriteSheet, error) {
	raw, err := assets.ReadFile(path.Join(dir, s.Image))
	if err != nil {
		return nil, fmt.Errorf("%w (gere sprites provisórios com: go run ./cmd/gensprites)", err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", s.Image, err)
	}
	if err := validateSprite(s, anims, img.Bounds().Dx(), img.Bounds().Dy()); err != nil {
		return nil, err
	}
	return &SpriteSheet{SpriteDef: s, img: ebiten.NewImageFromImage(img)}, nil
}

// validateSprite dá mensagens claras quando o JSON e o PNG não batem.
func validateSprite(s SpriteDef, names []string, imgW, imgH int) error {
	if s.FrameW <= 0 || s.FrameH <= 0 {
		return fmt.Errorf("frameWidth/frameHeight inválidos")
	}
	for _, n := range names {
		a := s.Animations[n]
		if a == nil {
			return fmt.Errorf("falta a animação %q em sprite.animations", n)
		}
		if a.Frames < 1 {
			return fmt.Errorf("animação %q: frames precisa ser >= 1", n)
		}
		if a.Frames*s.FrameW > imgW || (a.Row+1)*s.FrameH > imgH {
			return fmt.Errorf("animação %q (linha %d, %d quadros) sai da imagem %dx%d",
				n, a.Row, a.Frames, imgW, imgH)
		}
	}
	return nil
}
