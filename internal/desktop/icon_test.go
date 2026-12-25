package desktop

import (
	"bytes"
	"image/color"
	"image/png"
	"testing"
)

func TestIconSwiftWingDockAndTray(t *testing.T) {
	dockPNG := Icon(256, false)
	dockImg, err := png.Decode(bytes.NewReader(dockPNG))
	if err != nil {
		t.Fatalf("decode dock icon: %v", err)
	}
	if dockImg.Bounds().Dx() != 256 || dockImg.Bounds().Dy() != 256 {
		t.Fatalf("unexpected dock icon bounds: %v", dockImg.Bounds())
	}

	// Outer macOS HIG 100/1024 margin (25px at 256x256) and continuous squircle corner inset stay transparent.
	for _, pt := range [][2]int{{2, 2}, {20, 128}, {235, 128}, {128, 20}, {128, 235}, {34, 34}, {221, 221}} {
		if c := color.NRGBAModel.Convert(dockImg.At(pt[0], pt[1])).(color.NRGBA); c.A != 0 {
			t.Fatalf("expected transparent pixel outside 824/1024 HIG squircle at %v, got %+v", pt, c)
		}
	}

	// Inside the 824/1024 squircle tile background must be pure flat white (#FFFFFF), no gradient.
	for _, pt := range [][2]int{{28, 128}, {227, 128}, {52, 52}, {204, 52}, {52, 204}, {204, 204}, {128, 128}} {
		c := color.NRGBAModel.Convert(dockImg.At(pt[0], pt[1])).(color.NRGBA)
		if c.R != 255 || c.G != 255 || c.B != 255 || c.A != 255 {
			t.Fatalf("expected pure white #FFFFFF at %v, got %+v", pt, c)
		}
	}

	// Three flat blue facets of Scheme 01 (upper wing, lower wing, tail thruster).
	upper := color.NRGBAModel.Convert(dockImg.At(122, 96)).(color.NRGBA)
	lower := color.NRGBAModel.Convert(dockImg.At(160, 134)).(color.NRGBA)
	tail := color.NRGBAModel.Convert(dockImg.At(104, 152)).(color.NRGBA)
	for name, c := range map[string]color.NRGBA{"upper": upper, "lower": lower, "tail": tail} {
		if c.A != 255 || c.B < 160 || c.B <= c.R+40 {
			t.Fatalf("expected solid flat blue facet for %s, got %+v", name, c)
		}
	}
	if !(tail.R > upper.R && upper.G > lower.G) {
		t.Fatalf("expected distinct three-tone blue facets (tail=%+v, upper=%+v, lower=%+v)", tail, upper, lower)
	}

	// System tray template icon (monochrome black with transparent fuselage cut).
	trayPNG := Icon(36, true)
	trayImg, err := png.Decode(bytes.NewReader(trayPNG))
	if err != nil {
		t.Fatalf("decode tray icon: %v", err)
	}
	if c := color.NRGBAModel.Convert(trayImg.At(1, 1)).(color.NRGBA); c.A != 0 {
		t.Fatalf("expected transparent tray corner, got %+v", c)
	}
	if c := color.NRGBAModel.Convert(trayImg.At(18, 18)).(color.NRGBA); c.A != 0 {
		t.Fatalf("expected transparent negative-space fuselage channel at center (18,18), got %+v", c)
	}
	for name, pt := range map[string][2]int{"upper": {16, 10}, "lower": {26, 19}, "tail": {12, 24}} {
		c := color.NRGBAModel.Convert(trayImg.At(pt[0], pt[1])).(color.NRGBA)
		if c.A < 200 || c.R != 0 || c.G != 0 || c.B != 0 {
			t.Fatalf("expected opaque black template pixel for tray %s at %v, got %+v", name, pt, c)
		}
	}
}
