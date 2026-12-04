package imaging

import (
	"image"
	"image/color"
	"testing"

	"github.com/nekiro/ots-creator/internal/core/thing"
)

// sheet fills cols x rows textures of tex px; fill(col, row) returns the
// color and how many pixel rows of the texture are painted (0 = empty).
func sheet(cols, rows, tex int, fill func(col, row int) (color.NRGBA, int)) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, cols*tex, rows*tex))
	for r := range rows {
		for c := range cols {
			col, n := fill(c, r)
			for y := range n {
				for x := range tex {
					img.SetNRGBA(c*tex+x, r*tex+y, col)
				}
			}
		}
	}
	return img
}

var body = color.NRGBA{120, 60, 30, 255}

func full(int, int) (color.NRGBA, int) { return body, 60 }

func layoutOf(group *thing.FrameGroup) [7]int {
	return [7]int{int(group.Width), int(group.Height), int(group.Layers), int(group.PatternX), int(group.PatternY), int(group.PatternZ), int(group.Frames)}
}

func TestInferOutfit(t *testing.T) {
	blank := thing.New(1, thing.CategoryOutfit)
	mask := func(c, _ int) (color.NRGBA, int) {
		if c%2 == 1 {
			return color.NRGBA{255, 255, 0, 255}, 40 // yellow template
		}
		return body, 60
	}
	addons := func(_, r int) (color.NRGBA, int) {
		if r%3 == 0 {
			return body, 60
		}
		return body, 12 // small overlay
	}
	cases := []struct {
		name string
		img  *image.NRGBA
		want [7]int
	}{
		{"4x3 of 64 px: old outfit, three frames", sheet(4, 3, 64, full), [7]int{2, 2, 1, 4, 1, 1, 3}},
		{"4x9 of 64 px: idle + eight walking frames", sheet(4, 9, 64, full), [7]int{2, 2, 1, 4, 1, 1, 9}},
		{"32 px textures", sheet(4, 3, 32, full), [7]int{1, 1, 1, 4, 1, 1, 3}},
		{"mask layer", sheet(8, 3, 64, mask), [7]int{2, 2, 2, 4, 1, 1, 3}},
		{"mounted patterns", sheet(8, 3, 64, full), [7]int{2, 2, 1, 4, 1, 2, 3}},
		{"addons", sheet(4, 9, 64, addons), [7]int{2, 2, 1, 4, 3, 1, 3}},
	}
	for _, tc := range cases {
		group, err := InferLayout(tc.img, thing.CategoryOutfit, blank, 32)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got := layoutOf(group); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
		if w, h := group.SheetSize(32); w != tc.img.Rect.Dx() || h != tc.img.Rect.Dy() {
			t.Errorf("%s: layout sheet is %dx%d", tc.name, w, h)
		}
	}
}

func TestInferKeepsCurrentLayout(t *testing.T) {
	cur := thing.New(1, thing.CategoryOutfit)
	idle := cur.FrameGroups[0]
	idle.Resize(1, 1, 1, 4, 1, 1, 2, 300)
	idle.Sprites[0] = 7
	walk := idle.Clone()
	walk.Type = thing.FrameGroupWalking
	walk.Resize(1, 1, 1, 4, 1, 1, 4, 300)
	cur.FrameGroups = append(cur.FrameGroups, walk)
	group, err := InferLayout(sheet(4, 6, 32, full), thing.CategoryOutfit, cur, 32)
	if err != nil {
		t.Fatal(err)
	}
	if got := layoutOf(group); got != [7]int{1, 1, 1, 4, 1, 1, 6} {
		t.Fatalf("got %v", got)
	}
}

func TestInferPlain(t *testing.T) {
	item := thing.New(100, thing.CategoryItem)
	group, err := InferLayout(sheet(4, 2, 32, full), thing.CategoryItem, item, 32)
	if err != nil {
		t.Fatal(err)
	}
	if got := layoutOf(group); got != [7]int{1, 1, 1, 4, 1, 1, 2} {
		t.Fatalf("item got %v", got)
	}
	group, err = InferLayout(sheet(3, 3, 32, full), thing.CategoryMissile, thing.New(1, thing.CategoryMissile), 32)
	if err != nil {
		t.Fatal(err)
	}
	if got := layoutOf(group); got != [7]int{1, 1, 1, 3, 3, 1, 1} {
		t.Fatalf("missile got %v", got)
	}
	if _, err := InferLayout(image.NewNRGBA(image.Rect(0, 0, 40, 32)), thing.CategoryItem, item, 32); err == nil {
		t.Fatal("40 px wide sheet must fail")
	}
}

// addonSheet is a 64 px outfit sheet of four directions where every frame
// takes perFrame rows: the outfit and small overlays, its addons.
func addonSheet(rows, perFrame int) *image.NRGBA {
	return sheet(4, rows, 64, func(_, r int) (color.NRGBA, int) {
		if r%perFrame == 0 {
			return body, 60
		}
		return body, 12
	})
}

func TestInferOutfitAddonRows(t *testing.T) {
	blank := thing.New(1, thing.CategoryOutfit)
	withPatternY := func(patternY uint8) *thing.Thing {
		object := thing.New(1, thing.CategoryOutfit)
		group := object.FrameGroups[0]
		group.Resize(2, 2, 1, 4, patternY, 1, 1, 300)
		group.Sprites[0] = 7
		return object
	}
	cases := []struct {
		name    string
		img     *image.NRGBA
		current *thing.Thing
		hint    LayoutHint
		want    [7]int
		fail    bool
	}{
		{"four addons, two frames", addonSheet(10, 5), blank, LayoutHint{}, [7]int{2, 2, 1, 4, 5, 1, 2}, false},
		{"four addons, rows divide by three", addonSheet(45, 5), blank, LayoutHint{}, [7]int{2, 2, 1, 4, 5, 1, 9}, false},
		{"eight addons", addonSheet(18, 9), blank, LayoutHint{}, [7]int{2, 2, 1, 4, 9, 1, 2}, false},
		{"two addons into a four addon outfit", addonSheet(9, 3), withPatternY(5), LayoutHint{}, [7]int{2, 2, 1, 4, 3, 1, 3}, false},
		{"four addons into a four addon outfit", addonSheet(15, 5), withPatternY(5), LayoutHint{}, [7]int{2, 2, 1, 4, 5, 1, 3}, false},
		{"one addon is only read for a one addon outfit", addonSheet(6, 2), blank, LayoutHint{}, [7]int{2, 2, 1, 4, 1, 1, 6}, false},
		{"one addon into a one addon outfit", addonSheet(6, 2), withPatternY(2), LayoutHint{}, [7]int{2, 2, 1, 4, 2, 1, 3}, false},
		{"full rows stay frames in an addon outfit", sheet(4, 10, 64, full), withPatternY(5), LayoutHint{}, [7]int{2, 2, 1, 4, 1, 1, 10}, false},
		{"patternY given", sheet(4, 10, 64, full), blank, LayoutHint{PatternY: 5}, [7]int{2, 2, 1, 4, 5, 1, 2}, false},
		{"patternY given over the guess", addonSheet(15, 5), blank, LayoutHint{PatternY: 3}, [7]int{2, 2, 1, 4, 3, 1, 5}, false},
		{"patternY given over the current layout", addonSheet(5, 5), withPatternY(5), LayoutHint{PatternY: 1}, [7]int{2, 2, 1, 4, 1, 1, 5}, false},
		{"patternY that does not divide the rows", sheet(4, 9, 64, full), blank, LayoutHint{PatternY: 5}, [7]int{}, true},
		{"patternZ 2 of eight columns", sheet(8, 10, 64, full), blank, LayoutHint{PatternY: 5, PatternZ: 2}, [7]int{2, 2, 1, 4, 5, 2, 2}, false},
		{"patternZ 1 of eight columns is a mask layer", sheet(8, 3, 64, full), blank, LayoutHint{PatternZ: 1}, [7]int{2, 2, 2, 4, 1, 1, 3}, false},
		{"patternZ 2 of four columns", sheet(4, 3, 64, full), blank, LayoutHint{PatternZ: 2}, [7]int{}, true},
		{"negative patternY", sheet(4, 3, 64, full), blank, LayoutHint{PatternY: -1}, [7]int{}, true},
	}
	for _, tc := range cases {
		group, err := InferLayoutAs(tc.img, thing.CategoryOutfit, tc.current, 32, tc.hint)
		if tc.fail {
			if err == nil {
				t.Errorf("%s: must fail, got %v", tc.name, layoutOf(group))
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if got := layoutOf(group); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
		if w, h := group.SheetSize(32); w != tc.img.Rect.Dx() || h != tc.img.Rect.Dy() {
			t.Errorf("%s: layout sheet is %dx%d", tc.name, w, h)
		}
	}
}

func TestInferPlainAs(t *testing.T) {
	item := thing.New(100, thing.CategoryItem)
	cases := []struct {
		name string
		hint LayoutHint
		want [7]int
		fail bool
	}{
		{"patternY", LayoutHint{PatternY: 2}, [7]int{1, 1, 1, 4, 2, 1, 3}, false},
		{"patternZ", LayoutHint{PatternZ: 2}, [7]int{1, 1, 1, 2, 1, 2, 6}, false},
		{"both", LayoutHint{PatternY: 3, PatternZ: 4}, [7]int{1, 1, 1, 1, 3, 4, 2}, false},
		{"patternY that does not divide the rows", LayoutHint{PatternY: 4}, [7]int{}, true},
		{"patternZ that does not divide the columns", LayoutHint{PatternZ: 3}, [7]int{}, true},
	}
	for _, tc := range cases {
		group, err := InferLayoutAs(sheet(4, 6, 32, full), thing.CategoryItem, item, 32, tc.hint)
		if tc.fail {
			if err == nil {
				t.Errorf("%s: must fail, got %v", tc.name, layoutOf(group))
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
		} else if got := layoutOf(group); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
