package appui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/codemodify/office-shared/ui/docedit"
	"github.com/codemodify/office-shared/ui/slideedit"
)

// TestThePageOffersTheSameFormats: the web page's font colour, Shape
// Fill, Shape Outline, Outline Weight and size lists are the Go UIs'
// (the page keeps its own copies, in wui/web/src/main.ts).
func TestThePageOffersTheSameFormats(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "wui", "web", "src", "main.ts"))
	if err != nil {
		t.Fatal(err)
	}
	page := string(data)
	section := func(name string) string {
		at := strings.Index(page, "const "+name+" ")
		if at < 0 {
			at = strings.Index(page, "const "+name+":")
		}
		if at < 0 {
			t.Fatalf("main.ts has no %s", name)
		}
		end := strings.Index(page[at:], ";\n")
		return page[at : at+end]
	}
	colours := section("fontColours")
	for _, c := range docedit.FontColors {
		if !strings.Contains(colours, `["`+c.ID+`", "`+c.Name+`"]`) {
			t.Errorf("fontColours lacks %s", c.ID)
		}
	}
	shapes := section("shapeColours")
	for _, c := range ShapeColours {
		if strings.HasPrefix(c.Value, "var(--accent") {
			continue // made by a map over 1 to 6
		}
		if !strings.Contains(shapes, `["`+c.Value+`", "`+c.Label+`"]`) {
			t.Errorf("shapeColours lacks %s %s", c.Value, c.Label)
		}
	}
	if strings.Count(shapes, `", "`)+6 != len(ShapeColours) {
		t.Errorf("shapeColours holds another number of colours than %d", len(ShapeColours))
	}
	widths := section("outlineWidths")
	for _, w := range slideedit.OutlineWidths {
		if !strings.Contains(widths, `"`+w+`"`) {
			t.Errorf("outlineWidths lacks %s", w)
		}
	}
	sizes := section("fontSizes")
	want := `["` + strings.Join(FontSizes(), `", "`) + `"]`
	if !strings.Contains(sizes, want) {
		t.Errorf("fontSizes %s, want %s", sizes, want)
	}
}
