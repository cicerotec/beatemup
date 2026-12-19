// Command gensprites desenha spritesheets PROVISÓRIOS para personagens e inimigos.
//
// Ele lê o layout (linhas/quadros) de assets/characters/<id>/character.json
// e assets/enemies/<id>/enemy.json e pinta cada quadro a partir de um
// "esqueleto" (cabeça, tronco, braços e pernas) posicionado em poses.
//
// Arquivos:
//
//	pose.go   o esqueleto e as poses de cada animação
//	paint.go  o pintor: volumes com luz e sombra, contornos, cabeças
//	import.go usa arte pronta de art/<id>.png, se existir, em vez de desenhar
//	variant.go cria um personagem novo a partir da arte de outro (cabeça e cores)
//	looks.go  o visual de cada personagem (roupa, cores, cabelo) e cabeças desenhadas à mão
//
// Uso:
//
//	go run ./cmd/gensprites              # gera só os PNGs que ainda não existem
//	go run ./cmd/gensprites -only punk   # só um personagem/inimigo
//	go run ./cmd/gensprites -force       # SOBRESCREVE (apaga sua arte!)
//	go run ./cmd/gensprites -grid        # também salva sheet_grid.png com a grade e a âncora
package main

import (
	"encoding/json"
	"flag"
	"image"
	"image/draw"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"sort"
)

// ─── Leitura do character.json / enemy.json (só o bloco "sprite") ────────────

type charFile struct {
	Sprite struct {
		Image      string `json:"image"`
		FrameW     int    `json:"frameWidth"`
		FrameH     int    `json:"frameHeight"`
		AnchorX    int    `json:"anchorX"`
		AnchorY    int    `json:"anchorY"`
		Animations map[string]struct {
			Row    int `json:"row"`
			Frames int `json:"frames"`
		} `json:"animations"`
	} `json:"sprite"`
}

func main() {
	root := flag.String("dir", "assets", "pasta de assets")
	force := flag.Bool("force", false, "sobrescreve PNGs existentes (CUIDADO: apaga sua arte)")
	only := flag.String("only", "", "gera só este personagem/inimigo (ex.: dante, punk)")
	grid := flag.Bool("grid", false, "salva também <nome>_grid.png com a grade e a âncora desenhadas")
	flag.Parse()

	// pasta -> nome do JSON dentro de cada subpasta
	kinds := []struct{ dir, file string }{
		{"characters", "character.json"},
		{"enemies", "enemy.json"},
	}
	for _, k := range kinds {
		dir := filepath.Join(*root, k.dir)
		entries, err := os.ReadDir(dir)
		if err != nil {
			log.Fatalf("rode a partir da raiz do projeto: %v", err)
		}
		for _, e := range entries {
			if e.IsDir() && (*only == "" || e.Name() == *only) {
				generate(filepath.Join(dir, e.Name()), k.file, *force, *grid)
			}
		}
	}
}

func generate(dir, jsonFile string, force, grid bool) {
	id := filepath.Base(dir)
	lk, ok := looks[id]
	art := filepath.Join("art", id+".png")
	_, artErr := os.Stat(art)
	imp, derived := imports[id]
	hasArt := artErr == nil || derived && imp.from != nil
	if !ok && !hasArt {
		log.Printf("%s: sem visual definido em looks (cmd/gensprites), pulando", id)
		return
	}
	cf := readChar(filepath.Join(dir, jsonFile))
	out := filepath.Join(dir, cf.Sprite.Image)
	if _, err := os.Stat(out); err == nil && !force {
		log.Printf("%s: %s já existe, mantendo (use -force para sobrescrever)", id, out)
		return
	}
	var sheet *image.RGBA
	if hasArt {
		if !derived {
			log.Fatalf("%s: existe %s, mas falta a entrada em imports (import.go)", id, art)
		}
		layout := cf
		if imp.from != nil {
			// dir é assets/<tipo>/<id>: o personagem de origem fica em assets/characters.
			layout = readChar(filepath.Join(dir, "..", "..", "characters", imp.from.base, "character.json"))
		}
		var err error
		sheet, err = importSheet(art, cf, layout, imp)
		must(err)
		if imp.from != nil {
			log.Printf("%s: derivado da arte de %s", id, imp.from.base)
		} else {
			log.Printf("%s: usando a arte de %s", id, art)
		}
	} else {
		sheet = buildSheet(cf, lk)
	}
	must(savePNG(out, sheet))
	log.Printf("%s: gerado %s (%dx%d)", id, out, sheet.Bounds().Dx(), sheet.Bounds().Dy())
	if grid {
		g := out[:len(out)-len(filepath.Ext(out))] + "_grid.png"
		must(savePNG(g, withGrid(sheet, cf)))
		log.Printf("%s: gerado %s", id, g)
	}
}

func readChar(path string) (cf charFile) {
	data, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(data, &cf)
	}
	if err != nil {
		log.Fatalf("%s: %v", path, err)
	}
	return cf
}

func buildSheet(cf charFile, lk look) *image.RGBA {
	s := cf.Sprite
	cols, rows := 0, 0
	names := make([]string, 0, len(s.Animations))
	for name, a := range s.Animations {
		cols, rows = max(cols, a.Frames), max(rows, a.Row+1)
		names = append(names, name)
	}
	sort.Strings(names)
	sheet := image.NewRGBA(image.Rect(0, 0, cols*s.FrameW, rows*s.FrameH))
	for _, name := range names {
		a := s.Animations[name]
		for i := 0; i < a.Frames; i++ {
			p, ok := makePose(name, i, a.Frames, lk)
			if !ok && i == 0 {
				log.Printf("  animação %q desconhecida pelo gerador: usando pose parada", name)
			}
			frame := renderFrame(p, lk, s.FrameW, s.FrameH, float64(s.AnchorX), float64(s.AnchorY), i)
			r := image.Rect(i*s.FrameW, a.Row*s.FrameH, (i+1)*s.FrameW, (a.Row+1)*s.FrameH)
			draw.Draw(sheet, r, frame, image.Point{}, draw.Src)
		}
	}
	return sheet
}

// withGrid: cópia do sheet com as bordas dos quadros e a âncora marcadas (referência para desenhar).
func withGrid(src *image.RGBA, cf charFile) *image.RGBA {
	s := cf.Sprite
	b := src.Bounds()
	img := image.NewRGBA(b)
	draw.Draw(img, b, &image.Uniform{rgb(70, 70, 90)}, image.Point{}, draw.Src)
	draw.Draw(img, b, src, image.Point{}, draw.Over)
	line := rgb(120, 120, 150)
	for x := 0; x < b.Dx(); x += s.FrameW {
		for y := 0; y < b.Dy(); y++ {
			img.Set(x, y, line)
		}
	}
	for y := 0; y < b.Dy(); y += s.FrameH {
		for x := 0; x < b.Dx(); x++ {
			img.Set(x, y, line)
		}
	}
	for fy := 0; fy < b.Dy(); fy += s.FrameH {
		for fx := 0; fx < b.Dx(); fx += s.FrameW {
			for d := -2; d <= 2; d++ {
				img.Set(fx+s.AnchorX+d, fy+s.AnchorY, rgb(255, 60, 60))
				img.Set(fx+s.AnchorX, fy+s.AnchorY+d, rgb(255, 60, 60))
			}
		}
	}
	return img
}

func savePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func must(err error) {
	if err != nil {
		log.Fatalf("erro: %v", err)
	}
}
