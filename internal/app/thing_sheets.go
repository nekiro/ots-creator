package app

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"

	"github.com/nekiro/ots-creator/internal/core/imaging"
	"github.com/nekiro/ots-creator/internal/core/project"
	"github.com/nekiro/ots-creator/internal/core/thing"
	"github.com/nekiro/ots-creator/internal/formats/obd"
	"github.com/nekiro/ots-creator/internal/fsutil"
)

// AllGroups selects every frame group of a thing in one sheet (idle frames
// then walking frames).
const AllGroups = -1

// ExportSheet writes the sprite sheet of one frame group, or of the whole
// thing with AllGroups. The format follows the file extension (png, bmp or
// jpg); formats without alpha get a magenta background.
func (ts *ThingService) ExportSheet(category thing.Category, id uint32, group int, path string, transparent bool) error {
	proj, err := ts.session.Project()
	if err != nil {
		return err
	}
	img, err := renderSheet(proj, category, id, group, transparent)
	if err != nil {
		return err
	}
	data, err := imaging.Encode(img, imaging.FormatOf(path), imaging.Magenta)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, fsutil.FileMode)
}

// ExportSheets writes the sprite sheet of each thing into dir, named
// {category}_{id}.{format}, with every frame group in one sheet. A thing
// whose idle and walking groups have different layouts gets one sheet per
// group: {category}_{id}_idle and {category}_{id}_walking. dir is created
// when missing. transparent keeps alpha in png; other formats get a magenta
// background.
func (ts *ThingService) ExportSheets(category thing.Category, ids []uint32, dir, format string, transparent bool) ([]string, error) {
	format = imaging.FormatOf("x." + format)
	proj, err := ts.session.Project()
	if err != nil {
		return nil, err
	}
	transparent = transparent && format == "png"
	if err := os.MkdirAll(dir, fsutil.DirMode); err != nil {
		return nil, err
	}
	written := make([][]string, len(ids))
	err = ts.session.parallel("Exporting sprite sheets", len(ids), func(i int) error {
		id := ids[i]
		found, err := proj.Thing(category, id)
		if err != nil {
			return err
		}
		base := filepath.Join(dir, fmt.Sprintf("%s_%d", category, id))
		write := func(group int, path string) error {
			img, err := renderSheet(proj, category, id, group, transparent)
			if err != nil {
				return err
			}
			data, err := imaging.Encode(img, format, imaging.Magenta)
			if err != nil {
				return err
			}
			if err := os.WriteFile(path, data, fsutil.FileMode); err != nil {
				return err
			}
			written[i] = append(written[i], path)
			return nil
		}
		if _, ok := found.Stacked(); ok {
			return write(AllGroups, base+"."+format)
		}
		for group := range found.FrameGroups {
			if err := write(group, base+"_"+groupSuffix(group)+"."+format); err != nil {
				return err
			}
		}
		return nil
	})
	return slices.Concat(written...), err
}

func groupSuffix(group int) string {
	switch group {
	case 0:
		return "idle"
	case 1:
		return "walking"
	}
	return fmt.Sprintf("group%d", group)
}

func renderSheet(proj *project.Project, category thing.Category, id uint32, group int, transparent bool) (*image.NRGBA, error) {
	found, err := proj.Thing(category, id)
	if err != nil {
		return nil, err
	}
	var frameGroup *thing.FrameGroup
	switch {
	case group == AllGroups:
		var ok bool
		if frameGroup, ok = found.Stacked(); !ok {
			return nil, errors.New("idle and walking groups have different layouts; export them one by one")
		}
	case group < 0 || group >= len(found.FrameGroups):
		return nil, fmt.Errorf("no frame group %d", group)
	default:
		frameGroup = found.FrameGroups[group]
	}
	background := imaging.Magenta
	if transparent {
		background = color.NRGBA{}
	}
	var firstErr error
	img := imaging.Sheet(frameGroup, proj.SpriteSize(), background, func(slot int) []byte {
		spriteID := frameGroup.Sprites[slot]
		if spriteID == 0 {
			return nil
		}
		pixels, err := proj.SpritePixels(spriteID)
		if err != nil && firstErr == nil {
			firstErr = err
		}
		return pixels
	})
	return img, firstErr
}

// ImportSheet loads a sheet image into a thing. A sheet with the size of
// the given frame group replaces that group's sprites; any other sheet
// sets the layout from the image (see project.ImportSheet).
func (ts *ThingService) ImportSheet(category thing.Category, id uint32, group int, path string) error {
	return ts.ImportSheetAs(category, id, group, path, imaging.LayoutHint{})
}

// ImportSheetAs is ImportSheet with the pattern counts of hint taken as
// given: a sheet that does not have them in the current layout sets the
// layout, with these counts.
func (ts *ThingService) ImportSheetAs(category thing.Category, id uint32, group int, path string, hint imaging.LayoutHint) error {
	img, err := imaging.Load(path)
	if err != nil {
		return err
	}
	return ts.importSheet(category, id, group, img, hint)
}

// ImportPatterns copies pattern Y rows into a thing, from an object file
// (.otobj or .obd) or, without a file, from the thing from of the client;
// see project.ImportPatterns.
func (ts *ThingService) ImportPatterns(category thing.Category, id uint32, file string, from uint32, fromY, toY []int) error {
	return ts.editAll(func(proj *project.Project) error {
		var source *obd.Data
		if file != "" {
			var err error
			if source, err = readObject(file); err != nil {
				return err
			}
		}
		return proj.ImportPatterns(category, id, source, from, fromY, toY)
	})
}

func (ts *ThingService) PasteSheet(category thing.Category, id uint32, group int, data []byte) error {
	img, err := imaging.Decode(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("clipboard image: %w", err)
	}
	return ts.importSheet(category, id, group, img, imaging.LayoutHint{})
}

func (ts *ThingService) importSheet(category thing.Category, id uint32, group int, img *image.NRGBA, hint imaging.LayoutHint) error {
	return ts.editAll(func(proj *project.Project) error {
		found, err := proj.Thing(category, id)
		if err != nil {
			return err
		}
		if group < 0 || group >= len(found.FrameGroups) {
			return fmt.Errorf("no frame group %d", group)
		}
		frameGroup := found.FrameGroups[group]
		width, height := frameGroup.SheetSize(proj.SpriteSize())
		if width != img.Rect.Dx() || height != img.Rect.Dy() || (hint.PatternY != 0 && hint.PatternY != int(frameGroup.PatternY)) || (hint.PatternZ != 0 && hint.PatternZ != int(frameGroup.PatternZ)) {
			return proj.ImportSheetAs(category, id, img, hint)
		}
		pixels, err := imaging.SliceSheet(img, frameGroup, proj.SpriteSize())
		if err != nil {
			return err
		}
		return proj.SetGroupPixels(category, id, group, pixels)
	})
}

func (ts *ThingService) SetPixels(category thing.Category, id uint32, group int, slots []int, pixels [][]byte) error {
	return ts.editAll(func(proj *project.Project) error {
		return proj.SetSlotPixels(category, id, group, slots, pixels, "Paint")
	})
}

func (ts *ThingService) ShiftPixels(category thing.Category, id uint32, group, dx, dy int, singleTexture bool, frame, x, y, z int) error {
	return ts.editAll(func(proj *project.Project) error {
		texture := project.TexturePos{Frame: frame, PatternX: x, PatternY: y, PatternZ: z}
		return proj.ShiftPixels(category, id, group, dx, dy, !singleTexture, texture)
	})
}
