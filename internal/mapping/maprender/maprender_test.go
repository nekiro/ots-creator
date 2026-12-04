package maprender

import (
	"encoding/binary"
	"errors"
	"testing"

	"github.com/nekiro/ots-creator/internal/core/otitems"
	"github.com/nekiro/ots-creator/internal/core/thing"
	"github.com/nekiro/ots-creator/internal/mapping/materials"
	"github.com/nekiro/ots-creator/internal/mapping/otmap"
)

type fakeThings map[uint32]*thing.Thing

func (things fakeThings) Thing(_ thing.Category, id uint32) (*thing.Thing, error) {
	if found, ok := things[id]; ok {
		return found, nil
	}
	return nil, errors.New("missing")
}

func oneSpriteThing(sprite uint32) *thing.Thing {
	return &thing.Thing{FrameGroups: []*thing.FrameGroup{{
		Width: 1, Height: 1, Layers: 1, PatternX: 1, PatternY: 1, PatternZ: 1, Frames: 1, Sprites: []uint32{sprite},
	}}}
}

// testScene has a ground (100, sprite 7) and an item without client data
// (101) on tile (1, 2, 7).
func testScene(t *testing.T) *Scene {
	t.Helper()
	items := otitems.NewDB(otitems.ModeClient, []*otitems.Type{
		{ID: 100, ClientID: 100, Flags: otitems.FlagGround},
		{ID: 101, ClientID: 101},
	})
	m := otmap.New(64, 64)
	m.SetTile(otmap.Position{X: 1, Y: 2, Z: 7}, &otmap.Tile{
		Ground:  otmap.Item{ID: 100},
		Items:   []otmap.Item{{ID: 101, Ext: &otmap.ItemExt{Text: "hello", ActionID: 5}}},
		HouseID: 9,
	})
	return &Scene{
		Map: m, Items: items, Things: fakeThings{100: oneSpriteThing(7)}, SpriteSize: 32,
		IsBlocking: func(*otmap.Tile) bool { return true },
		Outfit:     func(string) materials.Outfit { return materials.Outfit{} },
	}
}

func TestEncodeChunks(t *testing.T) {
	scene := testScene(t)
	key := otmap.KeyOf(otmap.Position{X: 1, Y: 2, Z: 7})
	data := EncodeChunks(scene, []otmap.ChunkKey{key, otmap.MakeKey(1, 1, 7)})
	if binary.LittleEndian.Uint32(data) != uint32(key) || binary.LittleEndian.Uint16(data[4:]) != 1 {
		t.Fatalf("header %v", data[:6])
	}
	tile := data[6:]
	if index := binary.LittleEndian.Uint16(tile); index != 2<<otmap.ChunkBits|1 {
		t.Fatalf("local index %d", index)
	}
	flags := binary.LittleEndian.Uint16(tile[2:])
	for _, bit := range []uint16{tileHouse, tileBlocking, tileText, tileGround} {
		if flags&bit == 0 {
			t.Fatalf("flags %b miss %b", flags, bit)
		}
	}
	if house := binary.LittleEndian.Uint32(tile[4:]); house != 9 || tile[8] != 2 {
		t.Fatalf("house %d, %d items", house, tile[8])
	}
	// ground: id, subtype, flags; then the item with ids and text.
	if binary.LittleEndian.Uint16(tile[9:]) != 100 || binary.LittleEndian.Uint16(tile[14:]) != 101 || tile[18] != itemIDs|itemText {
		t.Fatalf("items %v", tile[9:19])
	}
	if length := binary.LittleEndian.Uint16(tile[19:]); length != 5 || string(tile[21:26]) != "hello" {
		t.Fatalf("text %q", tile[21:])
	}
	// The missing chunk has no tiles.
	if rest := tile[26:]; len(rest) != 6 || binary.LittleEndian.Uint16(rest[4:]) != 0 {
		t.Fatalf("empty chunk %v", rest)
	}
}

func TestBuildGeometryParts(t *testing.T) {
	scene := testScene(t)
	keys := []otmap.ChunkKey{otmap.MakeKey(0, 0, 7)}
	parts, rawSize, err := BuildGeometryParts(scene, keys, GeometryOptions{}, false)
	if err != nil || len(parts) != 1 || rawSize != len(parts[0]) {
		t.Fatalf("parts %d, raw %d, %v", len(parts), rawSize, err)
	}
	part := parts[0]
	quads, sprites := binary.LittleEndian.Uint32(part[4:]), binary.LittleEndian.Uint32(part[16:])
	// The ground sprite and a red marker for the item without sprites.
	if quads != 2 || sprites != 1 {
		t.Fatalf("%d quads, %d sprites", quads, sprites)
	}
	ground, marker := part[24:40], part[40:56]
	if binary.LittleEndian.Uint32(ground[4:]) != 7 || int16(binary.LittleEndian.Uint16(ground)) != 32 {
		t.Fatalf("ground quad %v", ground)
	}
	if sprite := binary.LittleEndian.Uint32(marker[4:]); sprite&spriteRect == 0 || marker[8] != unitByte(missingSpriteColor.red) {
		t.Fatalf("marker quad %v", marker)
	}
	if lights := binary.LittleEndian.Uint32(part[20:]); lights != 0 {
		t.Fatalf("%d lights", lights)
	}
	packed, packedRaw, err := BuildGeometry(scene, keys, GeometryOptions{ViewFlags: ViewHouses, House: 9})
	if err != nil || packedRaw != rawSize || len(packed) == 0 {
		t.Fatalf("packed %d bytes, raw %d, %v", len(packed), packedRaw, err)
	}
}

func TestMarkedItems(t *testing.T) {
	scene := testScene(t)
	scene.MarkedItems = map[uint16][3]uint8{100: {255, 255, 0}}
	keys := []otmap.ChunkKey{otmap.MakeKey(0, 0, 7)}
	quadsWith := func(viewFlags uint32) []byte {
		parts, _, err := BuildGeometryParts(scene, keys, GeometryOptions{ViewFlags: viewFlags}, false)
		if err != nil || len(parts) != 1 {
			t.Fatalf("parts %d, %v", len(parts), err)
		}
		return parts[0][24 : 24+binary.LittleEndian.Uint32(parts[0][4:])*16]
	}
	// Without the view flag: ground and the red marker of the item without sprites.
	if quads := quadsWith(0); len(quads) != 2*16 {
		t.Fatalf("%d quads without marked items", len(quads)/16)
	}
	// The yellow square covers the marked ground.
	quads := quadsWith(ViewMarkedItems)
	if len(quads) != 3*16 {
		t.Fatalf("%d quads with marked items", len(quads)/16)
	}
	mark := quads[16:32]
	if sprite := binary.LittleEndian.Uint32(mark[4:]); sprite&spriteRect == 0 || mark[8] != 255 || mark[9] != 255 || mark[10] != 0 {
		t.Fatalf("mark quad %v", mark)
	}
}

func TestCreatureWithoutOutfitMarker(t *testing.T) {
	scene := testScene(t)
	scene.Map.SetTile(otmap.Position{X: 3, Y: 2, Z: 7}, &otmap.Tile{
		Ext: &otmap.TileExt{Creatures: []otmap.Creature{{Name: "Ghost"}, {Name: "Nobody", NPC: true}}},
	})
	// "Ghost" has an outfit the client does not have, "Nobody" none at all.
	scene.Outfit = func(name string) materials.Outfit {
		if name == "Ghost" {
			return materials.Outfit{LookType: 999}
		}
		return materials.Outfit{}
	}
	keys := []otmap.ChunkKey{otmap.MakeKey(0, 0, 7)}
	parts, _, err := BuildGeometryParts(scene, keys, GeometryOptions{ViewFlags: ViewCreatures}, false)
	if err != nil || len(parts) != 1 {
		t.Fatalf("parts %d, %v", len(parts), err)
	}
	part := parts[0]
	quads := part[24 : 24+binary.LittleEndian.Uint32(part[4:])*16]
	// Ground, the item marker, then one marker per creature.
	if len(quads) != 4*16 {
		t.Fatalf("%d quads", len(quads)/16)
	}
	monster, npc := quads[32:48], quads[48:64]
	if sprite := binary.LittleEndian.Uint32(monster[4:]); sprite&spriteRect == 0 || monster[8] != unitByte(unknownCreatureColor.red) {
		t.Fatalf("monster marker %v", monster)
	}
	if sprite := binary.LittleEndian.Uint32(npc[4:]); sprite&spriteRect == 0 || npc[10] != unitByte(unknownNPCColor.blue) {
		t.Fatalf("npc marker %v", npc)
	}
}

// spritePixels gives sprite 7 fully opaque and every other sprite opaque
// only in the 4x4 square from (20, 4).
func spritePixels(id uint32) ([]byte, error) {
	pixels := make([]byte, 32*32*4)
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			if id == 7 || x >= 20 && x < 24 && y >= 4 && y < 8 {
				pixels[(y*32+x)*4+3] = 255
			}
		}
	}
	return pixels, nil
}

func TestBuildGeometryLights(t *testing.T) {
	scene := testScene(t)
	scene.SpritePixels = spritePixels
	torch := oneSpriteThing(8)
	torch.Props.HasLight, torch.Props.LightLevel, torch.Props.LightColor = true, 6, 206
	scene.Things.(fakeThings)[101] = torch
	parts, _, err := BuildGeometryParts(scene, []otmap.ChunkKey{otmap.MakeKey(0, 0, 7)}, GeometryOptions{}, false)
	if err != nil {
		t.Fatal(err)
	}
	part := parts[0]
	quads, sprites, lights := binary.LittleEndian.Uint32(part[4:]), binary.LittleEndian.Uint32(part[16:]), binary.LittleEndian.Uint32(part[20:])
	if lights != 1 {
		t.Fatalf("%d lights", lights)
	}
	// The opaque ground of tile (1, 2) hides the light under it (the first of three planes of 128 bytes).
	shades := part[len(part)-384:]
	if int(24+quads*16+sprites*4+8+4+384) != len(part) || binary.LittleEndian.Uint32(part[len(part)-388:]) != 384 || shades[(2*32+1)/8] != 1<<((2*32+1)%8) {
		t.Fatalf("part of %d bytes", len(part))
	}
	light := part[len(part)-396 : len(part)-388]
	// The center of the torch's drawn pixels on tile (1, 2): (32 + (20 + 23) / 2, 64 + (4 + 7) / 2).
	if x, y := int16(binary.LittleEndian.Uint16(light)), int16(binary.LittleEndian.Uint16(light[2:])); x != 53 || y != 69 || light[4] != 6 || light[5] != 206 {
		t.Fatalf("light %v", light)
	}
}

func TestLightOrigin(t *testing.T) {
	scene := testScene(t)
	builder := newGeometryBuilder(scene, GeometryOptions{})
	big := &thingLook{frameGroup: &thing.FrameGroup{Width: 2, Height: 2, Layers: 1, PatternX: 1, PatternY: 1, PatternZ: 1, Frames: 1, Sprites: []uint32{8, 8, 8, 8}}}
	// Without pixels: the middle of the 64x64 texture, whose top-left is a tile up and left.
	if origin := builder.lightOrigin(big, pattern{}); origin != (lightOrigin{0, 0}) {
		t.Fatalf("no pixels: %v", origin)
	}
	scene.SpritePixels = spritePixels
	big.lightOrigins = nil
	// Pixels at (20..23, 4..7) of every sprite: the top-left sprite (column 1, row 1) holds the leftmost and topmost ones.
	if origin := builder.lightOrigin(big, pattern{}); origin != (lightOrigin{-32 + (20+55)/2, -32 + (4+39)/2}) {
		t.Fatalf("pixels: %v", origin)
	}
}

func TestCanShade(t *testing.T) {
	scene := testScene(t)
	scene.SpritePixels = spritePixels
	items := otitems.NewDB(otitems.ModeClient, []*otitems.Type{
		{ID: 200, ClientID: 200, Flags: otitems.FlagGround},
		{ID: 201, ClientID: 201, Flags: otitems.FlagGround},
		{ID: 202, ClientID: 202, Flags: otitems.FlagGround},
		{ID: 203, ClientID: 203},
	})
	scene.Items = items
	seeThrough := oneSpriteThing(8)
	full := oneSpriteThing(8)
	full.Props.FullGround = true
	big := oneSpriteThing(8)
	big.Props.Ground = true
	big.FrameGroups[0].Width, big.FrameGroups[0].Height, big.FrameGroups[0].Sprites = 2, 2, []uint32{8, 8, 8, 8}
	scene.Things = fakeThings{200: seeThrough, 201: full, 202: big, 203: oneSpriteThing(7)}
	builder := newGeometryBuilder(scene, GeometryOptions{})
	for _, test := range []struct {
		tile otmap.Tile
		want bool
	}{
		{otmap.Tile{Ground: otmap.Item{ID: 200}}, false},
		{otmap.Tile{Ground: otmap.Item{ID: 201}}, true},
		{otmap.Tile{Ground: otmap.Item{ID: 202}}, true},
		{otmap.Tile{Ground: otmap.Item{ID: 200}, Items: []otmap.Item{{ID: 203}}}, true},
		{otmap.Tile{}, false},
	} {
		if got := builder.canShade(&test.tile); got != test.want {
			t.Fatalf("tile %+v: %v", test.tile, got)
		}
	}
}

func TestShadePlanes(t *testing.T) {
	scene := testScene(t)
	scene.SpritePixels = spritePixels
	ground := oneSpriteThing(7)
	ground.Props.Ground = true
	glass := oneSpriteThing(7)
	glass.Props.Translucent = true
	scene.Things = fakeThings{100: ground, 101: glass}
	parts, _, err := BuildGeometryParts(scene, []otmap.ChunkKey{otmap.MakeKey(0, 0, 7)}, GeometryOptions{}, false)
	if err != nil {
		t.Fatal(err)
	}
	// Tile (1, 2) hides the light under it, only dims it (the translucent item) and has a ground.
	shades := parts[0][len(parts[0])-384:]
	bit := 2*32 + 1
	for plane := range shadePlanes {
		if shades[plane*128+bit/8] != 1<<(bit%8) {
			t.Fatalf("plane %d: %v", plane, shades[plane*128:plane*128+16])
		}
	}
}

func TestTileTint(t *testing.T) {
	scene := testScene(t)
	tile := scene.Map.Tile(otmap.Position{X: 1, Y: 2, Z: 7})
	builder := newGeometryBuilder(scene, GeometryOptions{ViewFlags: ViewHouses | ViewPathing, House: 9})
	if color := builder.tileTint(tile, true); color.red != houseTint || color.green != blockingTint || color.blue != blockingTint {
		t.Fatalf("own house tint %+v", color)
	}
	builder.options.House = 1
	if color := builder.tileTint(tile, false); color.green != otherHouseTint {
		t.Fatalf("other house tint %+v", color)
	}
	builder.options.ViewFlags = ViewHighlight
	if color := builder.tileTint(tile, true); color.red != highlightByItemCount[0] || color.blue != 1 {
		t.Fatalf("highlight tint %+v", color)
	}
}

func TestStackPattern(t *testing.T) {
	cases := map[int][2]int{0: {0, 0}, 1: {0, 0}, 4: {3, 0}, 5: {0, 1}, 9: {0, 1}, 10: {1, 1}, 24: {1, 1}, 25: {2, 1}, 49: {2, 1}, 50: {3, 1}, 100: {3, 1}}
	for count, want := range cases {
		if x, y := stackPattern(count); x != want[0] || y != want[1] {
			t.Errorf("stackPattern(%d) = %d, %d, want %v", count, x, y, want)
		}
	}
}

func TestUnitByte(t *testing.T) {
	if unitByte(-1) != 0 || unitByte(0.5) != 128 || unitByte(2) != 255 {
		t.Fatal("unitByte")
	}
}
