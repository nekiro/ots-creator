package project

import (
	"errors"
	"fmt"

	"github.com/nekiro/ots-creator/internal/core/thing"
	"github.com/nekiro/ots-creator/internal/formats/obd"
)

// maxGroupSprites is the most sprite slots a frame group may get from an
// edit that grows it.
const maxGroupSprites = 1 << 16

// ImportPatterns copies pattern Y rows into a thing: row fromY[i] of the
// source becomes row toY[i], with every frame, pattern Z, pattern X, layer
// and tile of it. The source is an object file or, when file is nil, the
// thing from of the same category. This is how addons get into an outfit:
// row 0 is the outfit, row n its addon n.
//
// Frame groups are matched by index and must have the same layout but for
// pattern Y. The thing grows to the pattern Y the target rows need; its
// other rows keep their sprites. Sprites of a file are added to the
// client, empty ones become id 0 and equal ones are added once. It is one
// undo step.
func (p *Project) ImportPatterns(category thing.Category, id uint32, file *obd.Data, from uint32, fromY, toY []int) error {
	if len(fromY) == 0 || len(fromY) != len(toY) {
		return fmt.Errorf("fromY has %d rows and toY %d: give the same number, at least one", len(fromY), len(toY))
	}
	rows := 0
	for _, y := range toY {
		if y < 0 || y > 254 {
			return fmt.Errorf("target patternY row %d must be 0 to 254", y)
		}
		rows = max(rows, y+1)
	}
	var source *thing.Thing
	var pixels [][]byte
	if file != nil {
		var err error
		if source, pixels, err = p.objectFromFile(file); err != nil {
			return err
		}
		if source.Category != category {
			return fmt.Errorf("object is a %s, not a %s", source.Category, category)
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	current := p.things.Get(category, id)
	if current == nil {
		return fmt.Errorf("%s %d does not exist", category, id)
	}
	sourceName := "the file"
	if file != nil {
		// A file of a client that keeps frame groups the other way is
		// reshaped as on import, unless it already has those of the thing.
		if len(source.FrameGroups) != len(current.FrameGroups) {
			if fitted, ok := p.fitFrameGroups(source); ok {
				source = fitted
			}
		}
	} else {
		if source = p.things.Get(category, from); source == nil {
			return fmt.Errorf("%s %d does not exist", category, from)
		}
		sourceName = fmt.Sprintf("%s %d", category, from)
	}
	targetName := fmt.Sprintf("%s %d", category, id)
	if len(source.FrameGroups) != len(current.FrameGroups) {
		return fmt.Errorf("%s has %d frame group(s), %s has %d", sourceName, len(source.FrameGroups), targetName, len(current.FrameGroups))
	}
	object := current.Clone()
	for groupIndex, group := range object.FrameGroups {
		sourceGroup := source.FrameGroups[groupIndex]
		if difference := rowLayoutDifference(sourceGroup, group); difference != "" {
			return fmt.Errorf("frame group %d: %s (%s against %s)", groupIndex, difference, sourceName, targetName)
		}
		for _, y := range fromY {
			if y < 0 || y >= int(sourceGroup.PatternY) {
				return fmt.Errorf("frame group %d of %s has no patternY row %d (it has %d)", groupIndex, sourceName, y, sourceGroup.PatternY)
			}
		}
		if rows > int(group.PatternY) {
			if needed := group.TotalSprites() / int(group.PatternY) * rows; needed > maxGroupSprites {
				return fmt.Errorf("frame group %d would need %d sprites", groupIndex, needed)
			}
			group.Resize(group.Width, group.Height, group.Layers, group.PatternX, uint8(rows), group.PatternZ, group.Frames, category.DefaultDuration())
		}
	}

	edit := p.record(fmt.Sprintf("Import %d pattern row(s) into %s", len(fromY), targetName))
	spriteID := func(value uint32) uint32 { return value }
	if file != nil {
		// The slots of a file hold numbers of its pixels: add the ones
		// the copied rows use.
		var used [][]byte
		usedIndex := map[uint32]int{}
		for _, sourceGroup := range source.FrameGroups {
			eachRowSlot(sourceGroup, fromY, func(slot int) {
				number := sourceGroup.Sprites[slot]
				if _, ok := usedIndex[number]; number != 0 && !ok {
					usedIndex[number] = len(used)
					used = append(used, pixels[number-1])
				}
			})
		}
		ids := p.addSpritesDedup(edit, used)
		spriteID = func(number uint32) uint32 {
			if number == 0 {
				return 0
			}
			return ids[usedIndex[number]]
		}
	}
	for groupIndex, group := range object.FrameGroups {
		sourceGroup := source.FrameGroups[groupIndex]
		var copied []uint32
		eachRowSlot(sourceGroup, fromY, func(slot int) {
			copied = append(copied, spriteID(sourceGroup.Sprites[slot]))
		})
		next := 0
		eachRowSlot(group, toY, func(slot int) {
			group.Sprites[slot] = copied[next]
			next++
		})
	}
	edit.setThing(category, id, object)
	edit.commit()
	return nil
}

// rowLayoutDifference names the first part of the layout, other than
// pattern Y, that two frame groups do not share; empty when rows of one
// fit the other.
func rowLayoutDifference(source, target *thing.FrameGroup) string {
	parts := []struct {
		name           string
		source, target uint8
	}{
		{"width", source.Width, target.Width},
		{"height", source.Height, target.Height},
		{"layers", source.Layers, target.Layers},
		{"patternX", source.PatternX, target.PatternX},
		{"patternZ", source.PatternZ, target.PatternZ},
		{"frames", source.Frames, target.Frames},
	}
	for _, part := range parts {
		if part.source != part.target {
			return fmt.Sprintf("%s differs, %d against %d", part.name, part.source, part.target)
		}
	}
	return ""
}

// eachRowSlot calls fn with the sprite slot of every texture tile of the
// given pattern Y rows, row by row in a fixed order, so the slots of two
// groups with the same layout but for pattern Y pair up.
func eachRowSlot(group *thing.FrameGroup, rows []int, fn func(slot int)) {
	for _, y := range rows {
		for frame := range int(group.Frames) {
			for z := range int(group.PatternZ) {
				for x := range int(group.PatternX) {
					for layer := range int(group.Layers) {
						for tileY := range int(group.Height) {
							for tileX := range int(group.Width) {
								fn(group.SpriteIndex(tileX, tileY, layer, x, y, z, frame))
							}
						}
					}
				}
			}
		}
	}
}

// ResizeLayout holds the parts of a frame group layout to change; a zero
// field keeps the current value.
type ResizeLayout struct {
	Width, Height, Layers, PatternX, PatternY, PatternZ, Frames int
}

func (layout ResizeLayout) IsZero() bool { return layout == ResizeLayout{} }

// Apply resizes every frame group of object to the layout, keeping the
// sprites whose place still exists (see thing.FrameGroup.Resize) and
// leaving new places empty. All groups change together, so the idle and
// walking groups of an outfit stay in step; Frames is the exception and
// is only accepted for an object with one group.
func (layout ResizeLayout) Apply(object *thing.Thing) error {
	for _, value := range []int{layout.Width, layout.Height, layout.Layers, layout.PatternX, layout.PatternY, layout.PatternZ, layout.Frames} {
		if value < 0 || value > 255 {
			return fmt.Errorf("layout value %d must be 1 to 255", value)
		}
	}
	if layout.Frames != 0 && len(object.FrameGroups) != 1 {
		return errors.New("frames can only be set on an object with one frame group: this one has idle and walking groups, use import_sheet to change their frames")
	}
	pick := func(value int, current uint8) uint8 {
		if value == 0 {
			return current
		}
		return uint8(value)
	}
	for groupIndex, group := range object.FrameGroups {
		sized := [7]uint8{pick(layout.Width, group.Width), pick(layout.Height, group.Height), pick(layout.Layers, group.Layers),
			pick(layout.PatternX, group.PatternX), pick(layout.PatternY, group.PatternY), pick(layout.PatternZ, group.PatternZ), pick(layout.Frames, group.Frames)}
		needed := 1
		for _, value := range sized {
			if needed *= int(value); needed > maxGroupSprites {
				return fmt.Errorf("frame group %d of %s %d would need more than %d sprites", groupIndex, object.Category, object.ID, maxGroupSprites)
			}
		}
		group.Resize(sized[0], sized[1], sized[2], sized[3], sized[4], sized[5], sized[6], object.Category.DefaultDuration())
	}
	return nil
}
