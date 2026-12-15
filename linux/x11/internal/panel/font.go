package panel

import (
	_ "embed"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
)

// uiFont is the panel's typeface: a subset of Noto Sans CJK SC covering the
// panel's whole vocabulary plus ASCII, generated with fontTools from
// NotoSansCJK-Regular.ttc (SIL Open Font License 1.1 — see font/OFL.txt).
// Embedding it costs about 190 KB of binary and buys rendering that is
// identical on every machine, including ones without any CJK font.
//
//go:embed font/ui-subset.ttf
var uiFont []byte

// faces holds the two sizes the panel draws in; loaded once because the
// font never changes.
var faces struct {
	text  font.Face
	small font.Face
	err   error
	done  bool
}

// parseUIFont parses the embedded font. Tests use it to check coverage.
func parseUIFont() (*opentype.Font, error) {
	return opentype.Parse(uiFont)
}

// loadFaces parses the embedded font and rasterizes the two faces the panel
// uses. The font is a fixed asset of the binary, so a parse failure is a
// build-time bug; it is still reported rather than panicking because a
// settings window that cannot draw text must not take the snow down.
func loadFaces() error {
	if faces.done {
		return faces.err
	}
	faces.done = true
	f, err := opentype.Parse(uiFont)
	if err != nil {
		faces.err = err
		return err
	}
	faces.text, err = opentype.NewFace(f, &opentype.FaceOptions{
		Size: 15, DPI: 96, Hinting: font.HintingNone,
	})
	if err != nil {
		faces.err = err
		return err
	}
	faces.small, err = opentype.NewFace(f, &opentype.FaceOptions{
		Size: 12.5, DPI: 96, Hinting: font.HintingNone,
	})
	if err != nil {
		faces.err = err
		return err
	}
	return nil
}
