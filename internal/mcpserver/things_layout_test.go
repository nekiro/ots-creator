package mcpserver

import (
	"encoding/json"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/nekiro/ots-creator/internal/core/imaging"
	"github.com/nekiro/ots-creator/internal/core/thing"
	"github.com/nekiro/ots-creator/internal/formats/obd"
	"github.com/nekiro/ots-creator/internal/formats/otobj"
)

// writeOutfitSheet writes a PNG of four directions x rows textures of
// 32 px, each fully painted in its own color.
func writeOutfitSheet(t *testing.T, rows int) string {
	t.Helper()
	sheet := image.NewNRGBA(image.Rect(0, 0, 4*32, rows*32))
	for y := range rows * 32 {
		for x := range 4 * 32 {
			sheet.SetNRGBA(x, y, color.NRGBA{uint8(40 + x/32*50), uint8(20 + y/32*20), 90, 255})
		}
	}
	data, err := imaging.EncodePNG(sheet)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "outfit.png")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// writeOutfitObject writes an OTOBJ file of an outfit with idle and walking
// groups of one frame, four directions and two addons: addon 1 is painted,
// addon 2 is empty.
func writeOutfitObject(t *testing.T) string {
	t.Helper()
	object := thing.New(128, thing.CategoryOutfit)
	idle := object.FrameGroups[0]
	idle.Resize(1, 1, 1, 4, 3, 1, 1, 300)
	walking := idle.Clone()
	walking.Type = thing.FrameGroupWalking
	object.FrameGroups = append(object.FrameGroups, walking)
	data := &obd.Data{Version: obd.Version3, ClientVersion: 1098, Thing: object, SpriteSize: 32}
	for groupIndex, group := range object.FrameGroups {
		sprites := make([]obd.Sprite, len(group.Sprites))
		for slot := range sprites {
			pixels := make([]byte, 32*32*4)
			if row := slot / 4; row < 2 {
				for i := 0; i < len(pixels); i += 4 {
					pixels[i], pixels[i+1], pixels[i+2], pixels[i+3] = uint8(200+slot), uint8(100*groupIndex), uint8(row), 255
				}
			}
			sprites[slot] = obd.Sprite{Pixels: pixels}
		}
		data.Sprites = append(data.Sprites, sprites)
	}
	file, err := otobj.Encode(data, otobj.Options{Generator: "test"})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "outfit_128"+otobj.Ext)
	if err := os.WriteFile(path, file, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// outfitView returns an outfit as get_thing shows it.
func outfitView(t *testing.T, session *mcp.ClientSession, id int) thingView {
	t.Helper()
	text, _ := call(t, session, "get_thing", map[string]any{"category": "outfit", "id": id}, false)
	var view thingView
	if err := json.Unmarshal([]byte(text), &view); err != nil {
		t.Fatalf("get_thing: %v: %s", err, text)
	}
	return view
}

// patternRow returns the sprites of a pattern Y row of a frame group with
// one frame, one layer and one pattern Z.
func patternRow(group groupView, row int) []uint32 {
	perRow := int(group.PatternX) * int(group.Width) * int(group.Height)
	return group.Sprites[row*perRow : (row+1)*perRow]
}

func TestThingLayoutTools(t *testing.T) {
	session, _ := testSession(t)
	sheet := writeOutfitSheet(t, 10)

	// Ten painted rows are ten frames unless patternY tells the layout.
	call(t, session, "import_sheet", map[string]any{"category": "outfit", "id": 1, "sheet": sheet}, false)
	if view := outfitView(t, session, 1); len(view.FrameGroups) != 2 || view.FrameGroups[0].PatternY != 1 || view.FrameGroups[1].Frames != 9 {
		t.Fatalf("guessed layout: %+v", view.FrameGroups)
	}
	call(t, session, "import_sheet", map[string]any{"category": "outfit", "id": 1, "sheet": sheet, "patternY": 3}, true)
	call(t, session, "import_sheet", map[string]any{"category": "outfit", "id": 1, "sheet": sheet, "patternY": 5}, false)
	call(t, session, "create_thing", map[string]any{"category": "outfit", "id": 2, "sheet": sheet, "patternY": 5}, false)
	for _, id := range []int{1, 2} {
		view := outfitView(t, session, id)
		if len(view.FrameGroups) != 2 {
			t.Fatalf("outfit %d: %d groups", id, len(view.FrameGroups))
		}
		for _, group := range view.FrameGroups {
			if group.PatternY != 5 || group.PatternX != 4 || group.Frames != 1 || len(group.Sprites) != 20 {
				t.Fatalf("outfit %d with patternY 5: %+v", id, group)
			}
		}
	}
	full := outfitView(t, session, 1)

	layouts := []struct {
		name string
		args map[string]any
		want [7]uint8 // width, height, layers, patternX, patternY, patternZ, frames
		fail bool
	}{
		{"fewer addons", map[string]any{"patternY": 3}, [7]uint8{1, 1, 1, 4, 3, 1, 1}, false},
		{"more addons", map[string]any{"patternY": 5}, [7]uint8{1, 1, 1, 4, 5, 1, 1}, false},
		{"mounted patterns and a mask layer", map[string]any{"patternZ": 2, "layers": 2}, [7]uint8{1, 1, 2, 4, 5, 2, 1}, false},
		{"texture size and directions", map[string]any{"width": 2, "height": 2, "patternX": 2, "patternZ": 1, "layers": 1}, [7]uint8{2, 2, 1, 2, 5, 1, 1}, false},
		{"frames of an outfit with two groups", map[string]any{"frames": 3}, [7]uint8{}, true},
		{"value out of range", map[string]any{"patternY": 300}, [7]uint8{}, true},
	}
	for _, tc := range layouts {
		args := map[string]any{"category": "outfit", "ids": []int{1}}
		for key, value := range tc.args {
			args[key] = value
		}
		text, _ := call(t, session, "update_thing", args, tc.fail)
		if tc.fail {
			continue
		}
		var result struct {
			Changed int           `json:"changed"`
			Layouts []thingLayout `json:"layouts"`
		}
		if err := json.Unmarshal([]byte(text), &result); err != nil || result.Changed != 1 || len(result.Layouts) != 1 || result.Layouts[0].ID != 1 || len(result.Layouts[0].FrameGroups) != 2 {
			t.Fatalf("%s: %v: %s", tc.name, err, text)
		}
		view := outfitView(t, session, 1)
		for groupIndex, group := range view.FrameGroups {
			got := [7]uint8{group.Width, group.Height, group.Layers, group.PatternX, group.PatternY, group.PatternZ, group.Frames}
			layout := result.Layouts[0].FrameGroups[groupIndex]
			if got != tc.want || layout != (layoutView{group.Width, group.Height, group.Layers, group.PatternX, group.PatternY, group.PatternZ, group.Frames}) {
				t.Fatalf("%s: group %d is %v, want %v; result %s", tc.name, groupIndex, got, tc.want, text)
			}
		}
		switch tc.name {
		case "fewer addons":
			// The rows that stay keep their sprites, and it is one undo step.
			if !slices.Equal(view.FrameGroups[0].Sprites, full.FrameGroups[0].Sprites[:12]) {
				t.Fatalf("kept sprites %v of %v", view.FrameGroups[0].Sprites, full.FrameGroups[0].Sprites)
			}
			call(t, session, "client_undo", map[string]any{}, false)
			if before := outfitView(t, session, 1); before.FrameGroups[0].PatternY != 5 || !slices.Equal(before.FrameGroups[1].Sprites, full.FrameGroups[1].Sprites) {
				t.Fatalf("client_undo of a resize: %+v", before.FrameGroups)
			}
			call(t, session, "client_redo", map[string]any{}, false)
		case "more addons":
			// Dropped rows do not come back: new places are empty.
			if sprites := view.FrameGroups[0].Sprites; !slices.Equal(sprites[:12], full.FrameGroups[0].Sprites[:12]) || slices.Max(sprites[12:]) != 0 {
				t.Fatalf("grown sprites %v", sprites)
			}
		}
	}
	// One group: frames can be set, new frames get the default duration.
	text, _ := call(t, session, "update_thing", map[string]any{"ids": []int{101}, "frames": 3, "patternY": 2}, false)
	if !strings.Contains(text, `"frames":3`) || !strings.Contains(text, `"patternY":2`) {
		t.Fatalf("update_thing frames: %s", text)
	}
	text, _ = call(t, session, "get_thing", map[string]any{"id": 101}, false)
	if !strings.Contains(text, `"min":500`) {
		t.Fatalf("durations of new frames: %s", text)
	}
	// A layout that fails leaves the props of the same call unchanged.
	call(t, session, "update_thing", map[string]any{"ids": []int{101}, "patternY": 300, "props": map[string]any{"hangable": true}}, true)
	if text, _ = call(t, session, "get_thing", map[string]any{"id": 101}, false); strings.Contains(text, `"hangable":true`) {
		t.Fatalf("props changed by a failed layout: %s", text)
	}
	call(t, session, "update_thing", map[string]any{"ids": []int{101}, "props": map[string]any{"hangable": true}}, false)
	if text, _ = call(t, session, "get_thing", map[string]any{"id": 101}, false); !strings.Contains(text, `"hangable":true`) {
		t.Fatalf("hangable not shown: %s", text)
	}
}

func TestImportPatternsTool(t *testing.T) {
	session, _ := testSession(t)
	call(t, session, "import_sheet", map[string]any{"category": "outfit", "id": 1, "sheet": writeOutfitSheet(t, 6), "patternY": 3}, false)
	call(t, session, "create_thing", map[string]any{"category": "outfit", "id": 2, "sheet": writeOutfitSheet(t, 10), "patternY": 5}, false)
	base, other := outfitView(t, session, 1), outfitView(t, session, 2)
	if len(base.FrameGroups) != 2 || base.FrameGroups[0].PatternY != 3 || other.FrameGroups[0].PatternY != 5 {
		t.Fatalf("outfits: %+v %+v", base.FrameGroups, other.FrameGroups)
	}
	object := writeOutfitObject(t)

	failing := []struct {
		name string
		args map[string]any
	}{
		{"no source", map[string]any{"fromY": []int{1}, "toY": []int{3}}},
		{"two sources", map[string]any{"from": 2, "file": object, "fromY": []int{1}, "toY": []int{3}}},
		{"lists of different length", map[string]any{"from": 2, "fromY": []int{1, 2}, "toY": []int{3}}},
		{"source row that does not exist", map[string]any{"from": 2, "fromY": []int{5}, "toY": []int{3}}},
		{"missing source", map[string]any{"from": 9, "fromY": []int{1}, "toY": []int{3}}},
		{"missing file", map[string]any{"file": filepath.Join(t.TempDir(), "none.otobj"), "fromY": []int{1}, "toY": []int{3}}},
		{"file of another category", map[string]any{"category": "item", "id": 101, "file": object, "fromY": []int{1}, "toY": []int{1}}},
	}
	for _, tc := range failing {
		args := map[string]any{"category": "outfit", "id": 1}
		for key, value := range tc.args {
			args[key] = value
		}
		if text, _ := call(t, session, "import_patterns", args, true); text == "" {
			t.Fatalf("%s: no error text", tc.name)
		}
	}
	if view := outfitView(t, session, 1); view.FrameGroups[0].PatternY != 3 {
		t.Fatalf("failed imports changed the outfit: %+v", view.FrameGroups[0])
	}

	// Addons 3 and 4 of another outfit of the client.
	text, _ := call(t, session, "import_patterns", map[string]any{"category": "outfit", "id": 1, "from": 2, "fromY": []int{3, 4}, "toY": []int{3, 4}}, false)
	var merged thingView
	if err := json.Unmarshal([]byte(text), &merged); err != nil {
		t.Fatalf("import_patterns: %v: %s", err, text)
	}
	for groupIndex, group := range merged.FrameGroups {
		if group.PatternY != 5 || len(group.Sprites) != 20 {
			t.Fatalf("group %d: %+v", groupIndex, group)
		}
		for row := range 3 {
			if !slices.Equal(patternRow(group, row), patternRow(base.FrameGroups[groupIndex], row)) {
				t.Fatalf("group %d row %d changed: %v", groupIndex, row, group.Sprites)
			}
		}
		for row := 3; row < 5; row++ {
			if copied := patternRow(group, row); !slices.Equal(copied, patternRow(other.FrameGroups[groupIndex], row)) || slices.Min(copied) == 0 {
				t.Fatalf("group %d row %d: %v", groupIndex, row, copied)
			}
		}
	}

	// The two addons of an object file as addons 5 and 6.
	text, _ = call(t, session, "import_patterns", map[string]any{"category": "outfit", "id": 1, "file": object, "fromY": []int{1, 2}, "toY": []int{5, 6}}, false)
	var fromFile thingView
	if err := json.Unmarshal([]byte(text), &fromFile); err != nil {
		t.Fatalf("import_patterns file: %v: %s", err, text)
	}
	var added []uint32
	for groupIndex, group := range fromFile.FrameGroups {
		if group.PatternY != 7 {
			t.Fatalf("group %d: %+v", groupIndex, group)
		}
		if !slices.Equal(group.Sprites[:20], merged.FrameGroups[groupIndex].Sprites) {
			t.Fatalf("group %d rows 0-4 changed: %v", groupIndex, group.Sprites)
		}
		painted, empty := patternRow(group, 5), patternRow(group, 6)
		if slices.Min(painted) == 0 || slices.Max(empty) != 0 {
			t.Fatalf("group %d rows of the file: %v and %v", groupIndex, painted, empty)
		}
		added = append(added, painted...)
	}
	slices.Sort(added)
	if len(slices.Compact(added)) != 8 {
		t.Fatalf("the file has eight painted addon sprites, got %v", added)
	}

	call(t, session, "client_undo", map[string]any{}, false)
	if view := outfitView(t, session, 1); view.FrameGroups[0].PatternY != 5 {
		t.Fatalf("client_undo of import_patterns: %+v", view.FrameGroups[0])
	}
	call(t, session, "client_undo", map[string]any{}, false)
	if view := outfitView(t, session, 1); view.FrameGroups[0].PatternY != 3 || !slices.Equal(view.FrameGroups[0].Sprites, base.FrameGroups[0].Sprites) {
		t.Fatalf("second client_undo: %+v", view.FrameGroups[0])
	}
}
