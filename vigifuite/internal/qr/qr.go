// Package qr dessine un code QR : celui qui ouvre VigiFuite sur un téléphone. Le
// fabriquer ici évite de confier l'adresse à un site, ou d'ajouter une dépendance.
//
// Seul le nécessaire de la norme ISO/IEC 18004 est écrit : des octets, une
// correction d'erreurs moyenne (M), et les six premières tailles.
package qr

import (
	"errors"
	"fmt"
	"math/bits"
	"strings"
)

// MaxLength est la longueur maximale du texte, en octets.
const MaxLength = 106

// ErrTooLong est renvoyée quand le texte ne tient pas dans la plus grande taille.
var ErrTooLong = errors.New("texte trop long pour un code QR")

// versions donne, pour chaque taille, le nombre de blocs, puis d'octets de données
// et de correction dans chacun.
var versions = []struct{ blocks, data, check int }{
	{1, 16, 10}, {1, 28, 16}, {1, 44, 26}, {2, 32, 18}, {2, 43, 24}, {4, 27, 16},
}

// Code est un code QR carré.
type Code struct {
	Size  int
	dark  []bool
	fixed []bool // repères et format, que le masque ne doit pas toucher
}

// Encode prépare le code d'un texte.
func Encode(text string) (*Code, error) {
	for i, v := range versions {
		if len(text)+2 > v.blocks*v.data { // le mode et la longueur occupent deux octets
			continue
		}
		c := newCode(17 + 4*(i+1))
		c.place(codewords(text, v.blocks, v.data, v.check))
		c.chooseMask()
		return c, nil
	}
	return nil, ErrTooLong
}

// Dark indique si un module est sombre. Hors du code, tout est clair.
func (c *Code) Dark(x, y int) bool {
	return x >= 0 && y >= 0 && x < c.Size && y < c.Size && c.dark[y*c.Size+x]
}

// SVG dessine le code, entouré de la marge blanche qu'exige la norme. Son fond
// reste blanc même quand la page est sombre : certains lecteurs l'exigent.
func (c *Code) SVG() []byte {
	const margin = 4
	var b strings.Builder
	side := c.Size + 2*margin
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges"><path fill="#fff" d="M0 0h%dv%dH0z"/><path d="`, side, side, side, side)
	for y := range c.Size {
		for x := 0; x < c.Size; x++ {
			from := x
			for c.Dark(x, y) {
				x++
			}
			if x > from {
				fmt.Fprintf(&b, "M%d %dh%dv1h-%dz", from+margin, y+margin, x-from, x-from)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return []byte(b.String())
}

// --- Données et correction d'erreurs ---

// codewords met le texte en octets, le complète, ajoute la correction et entrelace
// les blocs.
func codewords(text string, blocks, data, check int) []byte {
	// Mode « octets » (0100), longueur, texte, puis fin (0000) : tout est décalé
	// d'un demi-octet.
	raw := "\x04" + string([]byte{byte(len(text))}) + text + "\x00"
	all := make([]byte, blocks*data)
	for i := range all {
		switch {
		case i+1 < len(raw):
			all[i] = raw[i]<<4 | raw[i+1]>>4
		case (i-len(raw))%2 != 0: // remplissage imposé : 236, 17, 236…
			all[i] = 0xEC
		default:
			all[i] = 0x11
		}
	}
	out := make([]byte, 0, blocks*(data+check))
	for i := range data {
		for b := range blocks {
			out = append(out, all[b*data+i])
		}
	}
	divisor := generator(check)
	rests := make([][]byte, blocks)
	for b := range blocks {
		rests[b] = remainder(all[b*data:(b+1)*data], divisor)
	}
	for i := range check {
		for b := range blocks {
			out = append(out, rests[b][i])
		}
	}
	return out
}

// multiply multiplie deux éléments du corps à 256 éléments de la norme.
func multiply(x, y byte) byte {
	z := 0
	for i := 7; i >= 0; i-- {
		z = z<<1 ^ z>>7*0x11D
		z ^= int(y>>i&1) * int(x)
	}
	return byte(z)
}

// generator calcule le polynôme de Reed-Solomon, sans son premier coefficient (1).
func generator(degree int) []byte {
	g := make([]byte, degree)
	g[degree-1] = 1
	root := byte(1)
	for range degree {
		for i := range g {
			g[i] = multiply(g[i], root)
			if i+1 < degree {
				g[i] ^= g[i+1]
			}
		}
		root = multiply(root, 2)
	}
	return g
}

func remainder(data, divisor []byte) []byte {
	rest := make([]byte, len(divisor))
	for _, b := range data {
		factor := b ^ rest[0]
		copy(rest, rest[1:])
		rest[len(rest)-1] = 0
		for i, d := range divisor {
			rest[i] ^= multiply(d, factor)
		}
	}
	return rest
}

// --- Dessin ---

func newCode(size int) *Code {
	c := &Code{Size: size, dark: make([]bool, size*size), fixed: make([]bool, size*size)}
	for i := range size { // lignes de synchronisation
		c.fix(6, i, i%2 == 0)
		c.fix(i, 6, i%2 == 0)
	}
	c.square(3, 3, "##.#.")
	c.square(size-4, 3, "##.#.")
	c.square(3, size-4, "##.#.")
	if size > 21 {
		c.square(size-7, size-7, "#.#")
	}
	c.format(0) // réserve la place
	return c
}

func (c *Code) fix(x, y int, dark bool) {
	if x >= 0 && y >= 0 && x < c.Size && y < c.Size {
		c.dark[y*c.Size+x], c.fixed[y*c.Size+x] = dark, true
	}
}

// square dessine un repère carré centré en (x, y). rings décrit ses anneaux, du
// centre vers le bord : « # » pour sombre, « . » pour clair.
func (c *Code) square(x, y int, rings string) {
	radius := len(rings) - 1
	for dy := -radius; dy <= radius; dy++ {
		for dx := -radius; dx <= radius; dx++ {
			c.fix(x+dx, y+dy, rings[max(dx, -dx, dy, -dy)] == '#')
		}
	}
}

// format écrit deux fois le masque choisi et le niveau de correction.
func (c *Code) format(mask int) {
	rest := mask << 10 // le niveau M vaut 00
	for i := 14; i >= 10; i-- {
		if rest>>i&1 == 1 {
			rest ^= 0x537 << (i - 10)
		}
	}
	word := (mask<<10 | rest) ^ 0x5412
	for i := range 15 {
		dark := word>>i&1 == 1
		switch { // autour du repère en haut à gauche
		case i < 6:
			c.fix(8, i, dark)
		case i < 8:
			c.fix(8, i+1, dark)
		case i == 8:
			c.fix(7, 8, dark)
		default:
			c.fix(14-i, 8, dark)
		}
		if i < 8 { // puis près des deux autres
			c.fix(c.Size-1-i, 8, dark)
		} else {
			c.fix(8, c.Size-15+i, dark)
		}
	}
	c.fix(8, c.Size-8, true) // toujours sombre
}

// place range les octets par colonnes de deux modules, de droite à gauche, en
// montant puis en descendant.
func (c *Code) place(words []byte) {
	i := 0
	for right := c.Size - 1; right > 0; right -= 2 {
		if right == 6 { // colonne de synchronisation
			right--
		}
		up := (right+1)&2 == 0
		for step := range c.Size {
			y := step
			if up {
				y = c.Size - 1 - step
			}
			for _, x := range [2]int{right, right - 1} {
				if !c.fixed[y*c.Size+x] && i < len(words)*8 {
					c.dark[y*c.Size+x] = words[i/8]>>(7-i%8)&1 == 1
					i++
				}
			}
		}
	}
}

var masks = [8]func(x, y int) bool{
	func(x, y int) bool { return (x+y)%2 == 0 },
	func(_, y int) bool { return y%2 == 0 },
	func(x, _ int) bool { return x%3 == 0 },
	func(x, y int) bool { return (x+y)%3 == 0 },
	func(x, y int) bool { return (x/3+y/2)%2 == 0 },
	func(x, y int) bool { return x*y%2+x*y%3 == 0 },
	func(x, y int) bool { return (x*y%2+x*y%3)%2 == 0 },
	func(x, y int) bool { return ((x+y)%2+x*y%3)%2 == 0 },
}

func (c *Code) apply(mask int) {
	for y := range c.Size {
		for x := range c.Size {
			if i := y*c.Size + x; !c.fixed[i] && masks[mask](x, y) {
				c.dark[i] = !c.dark[i]
			}
		}
	}
	c.format(mask)
}

// chooseMask garde le masque qui donne le dessin le plus facile à lire.
func (c *Code) chooseMask() {
	best, lowest := 0, 0
	for mask := range masks {
		c.apply(mask)
		if p := c.penalty(); mask == 0 || p < lowest {
			best, lowest = mask, p
		}
		c.apply(mask) // appliqué deux fois, un masque s'annule
	}
	c.apply(best)
}

// penalty note les défauts qui gênent la lecture : longues lignes, grands aplats,
// motifs semblables aux repères, déséquilibre entre clair et sombre.
func (c *Code) penalty() int {
	total, dark := 0, 0
	for y := range c.Size {
		var row, column uint64 // au plus 41 modules
		for x := range c.Size {
			row, column = row<<1|bit(c.Dark(x, y)), column<<1|bit(c.Dark(y, x))
			if x > 0 && y > 0 && c.Dark(x, y) == c.Dark(x-1, y) && c.Dark(x, y) == c.Dark(x, y-1) && c.Dark(x, y) == c.Dark(x-1, y-1) {
				total += 3
			}
		}
		dark += bits.OnesCount64(row)
		total += c.linePenalty(row) + c.linePenalty(column)
	}
	all := c.Size * c.Size
	return total + max(dark*20-all*10, all*10-dark*20)/all*10
}

func (c *Code) linePenalty(line uint64) int {
	total, run := 0, 0
	for i := range c.Size {
		if i > 0 && line>>i&1 == line>>(i-1)&1 {
			run++
		} else {
			run = 1
		}
		if run == 5 {
			total += 3
		} else if run > 5 {
			total++
		}
	}
	for i := 0; i+11 <= c.Size; i++ {
		if p := line >> i & 0x7FF; p == 0b10111010000 || p == 0b00001011101 {
			total += 40
		}
	}
	return total
}

func bit(b bool) uint64 {
	if b {
		return 1
	}
	return 0
}
