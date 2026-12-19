package main

import "testing"

// Testes das regras do especial (soco + pulo). Rode com: go test .

func newTestInput() *inputBuffer {
	return &inputBuffer{sinceAtk: chordFrames + 1, sinceJump: chordFrames + 1}
}

func TestChord(t *testing.T) {
	cases := []struct {
		name     string
		gap      int // frames entre os dois apertos
		jumpLast bool
		want     bool
	}{
		{"mesmo frame", 0, true, true},
		{"soco e logo pulo", 3, true, true},
		{"pulo e logo soco", 3, false, true},
		{"longe demais", chordFrames + 1, true, false},
	}
	for _, c := range cases {
		b := newTestInput()
		if c.gap == 0 {
			b.press(true, true)
		} else {
			b.press(c.jumpLast, !c.jumpLast)
			for range c.gap - 1 {
				b.press(false, false)
			}
			b.press(!c.jumpLast, c.jumpLast)
		}
		if got := b.special > 0; got != c.want {
			t.Errorf("%s: especial = %v, esperado %v", c.name, got, c.want)
		}
	}

	// O par só vale uma vez: socar logo depois não dispara outro especial.
	b := newTestInput()
	b.press(true, true)
	b.special = 0
	b.press(true, false)
	if b.special > 0 {
		t.Error("um soco depois do especial disparou outro especial")
	}
}

func TestSpecialHitsBothSides(t *testing.T) {
	chars, err := LoadCharacters()
	if err != nil {
		t.Fatal(err)
	}
	for _, def := range chars {
		p := NewPlayer(def)
		p.X = 200
		left := &Fighter{X: 170, Y: p.Y, HP: 50, MaxHP: 50, W: 33, Poise: 4}
		right := &Fighter{X: 230, Y: p.Y, HP: 50, MaxHP: 50, W: 33, Poise: 4}
		far := &Fighter{X: 400, Y: p.Y, HP: 50, MaxHP: 50, W: 33, Poise: 4}

		p.startAttack(def.Special)
		for p.Atk != nil {
			if p.isActive() && p.vulnerable() {
				t.Fatalf("%s: vulnerável no meio do giro", def.ID)
			}
			for _, e := range []*Fighter{left, right, far} {
				if hit, _ := tryHit(p.Fighter, e); hit {
					p.payCost()
				}
			}
			p.tick()
		}
		if left.State != StKnockdown || right.State != StKnockdown {
			t.Errorf("%s: o giro tem que derrubar os dois lados", def.ID)
		}
		if left.VX >= 0 || right.VX <= 0 {
			t.Errorf("%s: cada inimigo tem que voar para o seu lado", def.ID)
		}
		if far.HP != 50 {
			t.Errorf("%s: acertou quem estava longe", def.ID)
		}
		if want := def.HP - def.Special.Cost; p.HP != want {
			t.Errorf("%s: vida %d, esperado %d (custo cobrado uma vez só)", def.ID, p.HP, want)
		}
	}
}

func TestSpecialCost(t *testing.T) {
	chars, err := LoadCharacters()
	if err != nil {
		t.Fatal(err)
	}
	p := NewPlayer(chars[0])
	p.startAttack(p.def.Special)
	for p.Atk != nil { // ninguém por perto
		p.payCost()
		p.tick()
	}
	if p.HP != p.MaxHP {
		t.Error("girar no vazio não pode custar vida")
	}
	p.HP = p.def.Special.Cost
	if p.canSpecial() {
		t.Error("sem vida suficiente, o especial não pode sair")
	}
}
