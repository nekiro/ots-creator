package app

import (
	"bytes"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/nekiro/ots-creator/internal/core/client"
	"github.com/nekiro/ots-creator/internal/core/thing"
)

// TestThumbSubtype checks that the thumbnail of a stack or a fluid is the
// one the client draws for that count or fluid.
func TestThumbSubtype(t *testing.T) {
	session, projects, things, sprites, _ := newEnv(t)
	projects.New(v1098(), client.Features{})
	dir := t.TempDir()
	var paths []string
	for index := range 8 {
		path := filepath.Join(dir, string(rune('a'+index))+".png")
		writePNG(t, path, 32, 32, [4]byte{byte(10 * (index + 1)), 0, 0, 255})
		paths = append(paths, path)
	}
	ids, err := sprites.ImportImages(paths)
	if err != nil || len(ids) != 8 {
		t.Fatalf("import %v %v", ids, err)
	}
	handler := NewResources(session)
	// patternAt returns the pattern (x + 4*y) the thumbnail shows.
	patternAt := func(query string) int {
		t.Helper()
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest("GET", "/res/thumb/item/100"+query, nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", query, recorder.Code, recorder.Body)
		}
		img, err := png.Decode(bytes.NewReader(recorder.Body.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		return int(color.NRGBAModel.Convert(img.At(0, 0)).(color.NRGBA).R)/10 - 1
	}
	update := func(patternX, patternY uint8, set func(*thing.Properties)) {
		t.Helper()
		item, err := things.Get(thing.CategoryItem, 100)
		if err != nil {
			t.Fatal(err)
		}
		item.Props = thing.Properties{}
		set(&item.Props)
		group := item.FrameGroups[0]
		group.PatternX, group.PatternY = patternX, patternY
		group.Sprites = append(group.Sprites[:0:0], ids[:int(patternX)*int(patternY)]...)
		if err := things.Update(item); err != nil {
			t.Fatal(err)
		}
	}
	check := func(name string, want map[string]int) {
		t.Helper()
		for query, pattern := range want {
			if got := patternAt(query); got != pattern {
				t.Errorf("%s %q: pattern %d, want %d", name, query, got, pattern)
			}
		}
	}
	update(4, 2, func(props *thing.Properties) { props.Stackable = true })
	check("stack", map[string]int{"": 0, "?subtype=1": 0, "?subtype=3": 2, "?subtype=32": 6, "?subtype=100": 7, "?subtype=70000": 0})
	update(4, 2, func(props *thing.Properties) { props.FluidContainer = true })
	check("fluid", map[string]int{"": 0, "?subtype=2": 2, "?subtype=7": 7, "?subtype=10": 2})
	update(4, 2, func(*thing.Properties) {})
	check("plain", map[string]int{"?subtype=7": 0})
	update(2, 1, func(props *thing.Properties) { props.Stackable = true })
	check("stackable without stack patterns", map[string]int{"?subtype=100": 0})
}
