package qr

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

const address = "http://192.168.1.20:8800/"

func draw(c *Code) string {
	var b strings.Builder
	for y := range c.Size {
		for x := range c.Size {
			b.WriteByte(".#"[bit(c.Dark(x, y))])
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// Le dessin attendu et l'empreinte viennent d'un autre générateur, le module Python
// « qrcode » 8.3.1. Les codes ont aussi été relus par le lecteur ZXing.
func TestDessinDeReference(t *testing.T) {
	c, err := Encode(address)
	if err != nil {
		t.Fatal(err)
	}
	if got := draw(c); got != reference {
		t.Errorf("dessin inattendu :\n%s", got)
	}
	all := sha256.New()
	for n := 1; n <= MaxLength; n++ { // toutes les longueurs, donc toutes les tailles
		c, err := Encode(strings.Repeat(address, 5)[:n])
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprint(all, draw(c))
	}
	if got := hex.EncodeToString(all.Sum(nil)); got != "2b0d2d1c6416d4a73f9fbe836d4e8a56510a39f9baf144eee61910bca73eb307" {
		t.Errorf("un des dessins a changé : %s", got)
	}
	if _, err := Encode(strings.Repeat("x", MaxLength+1)); !errors.Is(err, ErrTooLong) {
		t.Errorf("texte trop long : %v", err)
	}
}

// Le SVG assombrit exactement les bons modules, et garde la marge claire.
func TestSVG(t *testing.T) {
	c, err := Encode(address)
	if err != nil {
		t.Fatal(err)
	}
	image := string(c.SVG())
	if !strings.Contains(image, `viewBox="0 0 33 33"`) {
		t.Errorf("marge absente : %.120s", image)
	}
	dark := map[[2]int]bool{}
	for _, run := range regexp.MustCompile(`M(\d+) (\d+)h(\d+)v1h-(\d+)z`).FindAllStringSubmatch(image, -1) {
		x, _ := strconv.Atoi(run[1])
		y, _ := strconv.Atoi(run[2])
		width, _ := strconv.Atoi(run[3])
		if run[3] != run[4] {
			t.Errorf("trait mal fermé : %s", run[0])
		}
		for i := range width {
			dark[[2]int{x + i - 4, y - 4}] = true
		}
	}
	for y := range c.Size {
		for x := range c.Size {
			if dark[[2]int{x, y}] != c.Dark(x, y) {
				t.Fatalf("module (%d, %d) mal dessiné", x, y)
			}
		}
	}
	if len(dark) != strings.Count(reference, "#") {
		t.Errorf("%d modules sombres dans l'image, %d attendus", len(dark), strings.Count(reference, "#"))
	}
}

const reference = `#######..##..#..#.#######
#.....#.#....#....#.....#
#.###.#.#..#....#.#.###.#
#.###.#.##.#.####.#.###.#
#.###.#...##..#...#.###.#
#.....#....#....#.#.....#
#######.#.#.#.#.#.#######
........#.#.#............
#.....#.#...##.####..###.
#.##.#.###.#.#.###..####.
#####.#####..#.#..##.#.##
.........###...##...##..#
.#...########.#.###.....#
##..#...#.#..###.......#.
#....####.###..#.#.#.#.##
#.#.#..###.#..#.#...#.#.#
#.#..###..####..#####.#..
........#...#####...#.#..
#######..###.##.#.#.##..#
#.....#...##....#...#..##
#.###.#..#.###.########..
#.###.#..#.##.....##.#.##
#.###.#...#.#....#....#.#
#.....#..#..#..##.###...#
#######.##.#..###.#..#..#
`
