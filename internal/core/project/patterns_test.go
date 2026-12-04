package project

import (
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/nekiro/ots-creator/internal/core/client"
	"github.com/nekiro/ots-creator/internal/core/imaging"
	"github.com/nekiro/ots-creator/internal/core/thing"
	"github.com/nekiro/ots-creator/internal/formats/obd"
	"github.com/nekiro/ots-creator/internal/formats/otobj"
)

// rowOutfit gives an outfit of project one frame group of four directions
// whose pattern Y row n holds the sprite rows[n] in every direction.
func rowOutfit(t *testing.T, project *Project, id uint32, rows ...uint32) {
	t.Helper()
	object, err := project.Thing(thing.CategoryOutfit, id)
	if err != nil {
		t.Fatal(err)
	}
	group := object.FrameGroups[0]
	group.Resize(1, 1, 1, 4, uint8(len(rows)), 1, 1, 300)
	for y, sprite := range rows {
		for x := range 4 {
			group.Sprites[group.SpriteIndex(0, 0, 0, x, y, 0, 0)] = sprite
		}
	}
	if err := project.UpdateThing(object); err != nil {
		t.Fatal(err)
	}
}

// rowSprites returns the sprite of each pattern Y row of the first frame
// group of an outfit; it fails when a row holds more than one.
func rowSprites(t *testing.T, project *Project, id uint32) []uint32 {
	t.Helper()
	object, err := project.Thing(thing.CategoryOutfit, id)
	if err != nil {
		t.Fatal(err)
	}
	group := object.FrameGroups[0]
	if err := group.Validate(); err != nil {
		t.Fatal(err)
	}
	rows := make([]uint32, group.PatternY)
	for y := range rows {
		rows[y] = group.Sprites[group.SpriteIndex(0, 0, 0, 0, y, 0, 0)]
		for x := range int(group.PatternX) {
			if sprite := group.Sprites[group.SpriteIndex(0, 0, 0, x, y, 0, 0)]; sprite != rows[y] {
				t.Fatalf("row %d holds sprites %d and %d", y, rows[y], sprite)
			}
		}
	}
	return rows
}

// rowFile returns an object file of an outfit with the layout of
// rowOutfit, read back from its OTOBJ form; row n has the pixels rows[n].
func rowFile(t *testing.T, category thing.Category, rows ...[]byte) *obd.Data {
	t.Helper()
	object := thing.New(128, category)
	group := object.FrameGroups[0]
	group.Resize(1, 1, 1, 4, uint8(len(rows)), 1, 1, 300)
	sprites := make([]obd.Sprite, len(group.Sprites))
	for y, pixels := range rows {
		for x := range 4 {
			sprites[group.SpriteIndex(0, 0, 0, x, y, 0, 0)] = obd.Sprite{Pixels: pixels}
		}
	}
	file, err := otobj.Encode(&obd.Data{Version: obd.Version3, ClientVersion: 1098, Thing: object, SpriteSize: 32, Sprites: [][]obd.Sprite{sprites}}, otobj.Options{Generator: "test"})
	if err != nil {
		t.Fatal(err)
	}
	data, err := otobj.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestImportPatterns(t *testing.T) {
	empty := make([]byte, 32*32*4)
	// Outfit 1 has two addons (sprites 1 to 3), outfit 2 two others (4 to 6).
	setup := func(t *testing.T) *Project {
		project := New(v1098(), client.Features{})
		if _, err := project.AddSprites([][]byte{solid(1, 1, 1), solid(2, 2, 2), solid(3, 3, 3), solid(4, 4, 4), solid(5, 5, 5), solid(6, 6, 6)}); err != nil {
			t.Fatal(err)
		}
		if _, err := project.AddThing(thing.CategoryOutfit); err != nil {
			t.Fatal(err)
		}
		rowOutfit(t, project, 1, 1, 2, 3)
		rowOutfit(t, project, 2, 4, 5, 6)
		return project
	}
	file := func(t *testing.T) *obd.Data {
		return rowFile(t, thing.CategoryOutfit, solid(9, 9, 9), solid(7, 7, 7), empty)
	}
	cases := []struct {
		name        string
		file        func(t *testing.T) *obd.Data
		from        uint32
		fromY, toY  []int
		want        []uint32
		wantSprites uint32
	}{
		{"addons of another outfit become addons 3 and 4", nil, 2, []int{1, 2}, []int{3, 4}, []uint32{1, 2, 3, 5, 6}, 6},
		{"rows in another order", nil, 2, []int{2, 1}, []int{3, 4}, []uint32{1, 2, 3, 6, 5}, 6},
		{"a row past the next one leaves a gap", nil, 2, []int{1}, []int{4}, []uint32{1, 2, 3, 0, 5}, 6},
		{"existing rows are replaced without growing", nil, 2, []int{0, 2}, []int{0, 1}, []uint32{4, 6, 3}, 6},
		{"rows of the outfit itself", nil, 1, []int{1, 2}, []int{2, 1}, []uint32{1, 3, 2}, 6},
		{"addons of a file: one new sprite, the empty row is sprite 0", file, 0, []int{1, 2}, []int{3, 4}, []uint32{1, 2, 3, 7, 0}, 7},
		{"only the copied rows of a file add sprites", file, 0, []int{2}, []int{3}, []uint32{1, 2, 3, 0}, 6},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			project := setup(t)
			var source *obd.Data
			if tc.file != nil {
				source = tc.file(t)
			}
			if err := project.ImportPatterns(thing.CategoryOutfit, 1, source, tc.from, tc.fromY, tc.toY); err != nil {
				t.Fatal(err)
			}
			if got := rowSprites(t, project, 1); !slices.Equal(got, tc.want) {
				t.Fatalf("rows %v, want %v", got, tc.want)
			}
			if count := project.Info().Counts.Sprites; count != tc.wantSprites {
				t.Fatalf("%d sprites, want %d", count, tc.wantSprites)
			}
			if tc.from != 1 {
				if got := rowSprites(t, project, 2); !slices.Equal(got, []uint32{4, 5, 6}) {
					t.Fatalf("source changed: %v", got)
				}
			}
			project.Undo()
			if got := rowSprites(t, project, 1); !slices.Equal(got, []uint32{1, 2, 3}) || project.Info().Counts.Sprites != 6 {
				t.Fatalf("one undo step must restore the outfit: rows %v, %d sprites", got, project.Info().Counts.Sprites)
			}
		})
	}
}

func TestImportPatternsErrors(t *testing.T) {
	project := New(v1098(), client.Features{})
	for range 3 {
		if _, err := project.AddThing(thing.CategoryOutfit); err != nil {
			t.Fatal(err)
		}
	}
	rowOutfit(t, project, 1, 0, 0, 0)
	rowOutfit(t, project, 2, 0, 0, 0)
	// Outfit 3 has two directions, outfit 4 a second frame group.
	narrow, _ := project.Thing(thing.CategoryOutfit, 3)
	narrow.FrameGroups[0].Resize(1, 1, 1, 2, 3, 1, 1, 300)
	groups, _ := project.Thing(thing.CategoryOutfit, 4)
	groups.FrameGroups[0].Resize(1, 1, 1, 4, 3, 1, 1, 300)
	walking := groups.FrameGroups[0].Clone()
	walking.Type = thing.FrameGroupWalking
	groups.FrameGroups = append(groups.FrameGroups, walking)
	if err := project.UpdateThings([]*thing.Thing{narrow, groups}); err != nil {
		t.Fatal(err)
	}
	before := project.Info()
	cases := []struct {
		name       string
		file       *obd.Data
		id, from   uint32
		fromY, toY []int
		want       string
	}{
		{"no rows", nil, 1, 2, nil, nil, "at least one"},
		{"lists of different length", nil, 1, 2, []int{1, 2}, []int{3}, "same number"},
		{"source row that does not exist", nil, 1, 2, []int{3}, []int{3}, "no patternY row 3"},
		{"negative target row", nil, 1, 2, []int{1}, []int{-1}, "0 to 254"},
		{"missing target", nil, 9, 2, []int{1}, []int{3}, "outfit 9 does not exist"},
		{"missing source", nil, 1, 9, []int{1}, []int{3}, "outfit 9 does not exist"},
		{"other patternX", nil, 1, 3, []int{1}, []int{3}, "patternX differs, 2 against 4"},
		{"other number of frame groups", nil, 1, 4, []int{1}, []int{3}, "2 frame group(s)"},
		{"file of another category", rowFile(t, thing.CategoryEffect, solid(1, 1, 1)), 1, 0, []int{0}, []int{3}, "is a effect"},
	}
	for _, tc := range cases {
		err := project.ImportPatterns(thing.CategoryOutfit, tc.id, tc.file, tc.from, tc.fromY, tc.toY)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error %v, want %q", tc.name, err, tc.want)
		}
	}
	if after := project.Info(); after.Counts != before.Counts {
		t.Fatalf("failed imports changed the client: %+v", after.Counts)
	}
	if got := rowSprites(t, project, 1); len(got) != 3 {
		t.Fatalf("failed imports changed the outfit: %v", got)
	}
}

func TestResizeLayout(t *testing.T) {
	// An outfit with idle and walking groups of four directions and two
	// addons; every slot holds its own index plus one.
	outfit := func(groups int) *thing.Thing {
		object := thing.New(1, thing.CategoryOutfit)
		object.FrameGroups[0].Resize(1, 1, 1, 4, 3, 1, 2, 300)
		if groups == 2 {
			walking := object.FrameGroups[0].Clone()
			walking.Type = thing.FrameGroupWalking
			object.FrameGroups = append(object.FrameGroups, walking)
		}
		for _, group := range object.FrameGroups {
			for slot := range group.Sprites {
				group.Sprites[slot] = uint32(slot + 1)
			}
		}
		return object
	}
	cases := []struct {
		name   string
		groups int
		layout ResizeLayout
		want   [7]int // width, height, layers, patternX, patternY, patternZ, frames
		fail   string
	}{
		{"more addons", 2, ResizeLayout{PatternY: 5}, [7]int{1, 1, 1, 4, 5, 1, 2}, ""},
		{"fewer addons", 2, ResizeLayout{PatternY: 2}, [7]int{1, 1, 1, 4, 2, 1, 2}, ""},
		{"mounted patterns and a mask layer", 2, ResizeLayout{PatternZ: 2, Layers: 2}, [7]int{1, 1, 2, 4, 3, 2, 2}, ""},
		{"texture size and directions", 2, ResizeLayout{Width: 2, Height: 2, PatternX: 2}, [7]int{2, 2, 1, 2, 3, 1, 2}, ""},
		{"frames of one group", 1, ResizeLayout{Frames: 4, PatternY: 5}, [7]int{1, 1, 1, 4, 5, 1, 4}, ""},
		{"frames of two groups", 2, ResizeLayout{Frames: 4}, [7]int{}, "import_sheet"},
		{"value out of range", 2, ResizeLayout{PatternY: 256}, [7]int{}, "1 to 255"},
		{"negative value", 2, ResizeLayout{Layers: -1}, [7]int{}, "1 to 255"},
		{"too many sprites", 1, ResizeLayout{Width: 255, Height: 255, Layers: 255, PatternX: 255}, [7]int{}, "sprites"},
	}
	for _, tc := range cases {
		object := outfit(tc.groups)
		err := tc.layout.Apply(object)
		if tc.fail != "" {
			if err == nil || !strings.Contains(err.Error(), tc.fail) {
				t.Errorf("%s: error %v, want %q", tc.name, err, tc.fail)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if err := object.Validate(); err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		before := outfit(tc.groups)
		for groupIndex, group := range object.FrameGroups {
			if got := [7]int{int(group.Width), int(group.Height), int(group.Layers), int(group.PatternX), int(group.PatternY), int(group.PatternZ), int(group.Frames)}; got != tc.want {
				t.Errorf("%s: group %d is %v, want %v", tc.name, groupIndex, got, tc.want)
				continue
			}
			// A place both layouts have keeps its sprite, every other is empty.
			old := before.FrameGroups[groupIndex]
			for frame := range int(group.Frames) {
				for z := range int(group.PatternZ) {
					for y := range int(group.PatternY) {
						for x := range int(group.PatternX) {
							for layer := range int(group.Layers) {
								for tileY := range int(group.Height) {
									for tileX := range int(group.Width) {
										want := uint32(0)
										if frame < int(old.Frames) && z < int(old.PatternZ) && y < int(old.PatternY) && x < int(old.PatternX) && layer < int(old.Layers) && tileY < int(old.Height) && tileX < int(old.Width) {
											want = old.Sprites[old.SpriteIndex(tileX, tileY, layer, x, y, z, frame)]
										}
										if got := group.Sprites[group.SpriteIndex(tileX, tileY, layer, x, y, z, frame)]; got != want {
											t.Fatalf("%s: group %d frame %d z %d y %d x %d layer %d tile %d,%d holds %d, want %d", tc.name, groupIndex, frame, z, y, x, layer, tileX, tileY, got, want)
										}
									}
								}
							}
						}
					}
				}
			}
		}
	}
	if !(ResizeLayout{}).IsZero() || (ResizeLayout{PatternY: 5}).IsZero() {
		t.Fatal("IsZero")
	}
}

func TestImportSheetAs(t *testing.T) {
	// 4 directions x 10 rows of 32 px, every row fully painted: read as
	// ten frames unless the pattern Y is given.
	project := New(v1098(), client.Features{})
	img := image.NewNRGBA(image.Rect(0, 0, 4*32, 10*32))
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i-3], img.Pix[i] = byte(i/1024), 255
	}
	if err := project.ImportSheet(thing.CategoryOutfit, 1, img); err != nil {
		t.Fatal(err)
	}
	if o, _ := project.Thing(thing.CategoryOutfit, 1); o.FrameGroups[0].PatternY != 1 || len(o.FrameGroups) != 2 || o.FrameGroups[1].Frames != 9 {
		t.Fatalf("guessed layout: %+v", o.FrameGroups[0])
	}
	if err := project.ImportSheetAs(thing.CategoryOutfit, 1, img, imaging.LayoutHint{PatternY: 5}); err != nil {
		t.Fatal(err)
	}
	o, _ := project.Thing(thing.CategoryOutfit, 1)
	if len(o.FrameGroups) != 2 {
		t.Fatalf("%d groups", len(o.FrameGroups))
	}
	for _, group := range o.FrameGroups {
		if group.PatternY != 5 || group.PatternX != 4 || group.Frames != 1 || group.Validate() != nil {
			t.Fatalf("group %+v", group)
		}
	}
	if err := project.ImportSheetAs(thing.CategoryOutfit, 1, img, imaging.LayoutHint{PatternY: 3}); err == nil {
		t.Fatal("ten rows do not fit patternY 3")
	}
}
