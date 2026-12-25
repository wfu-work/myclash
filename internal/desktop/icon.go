package desktop

import (
	"bytes"
	"image/png"

	"github.com/egoist/mygo/ui"
)

var dockSquircle = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1024 1024"><path fill="#FFFFFF" d="M 100 380 C 100 264 114 211.4 162.7 162.7 C 211.4 114 264 100 380 100 L 644 100 C 760 100 812.6 114 861.3 162.7 C 910 211.4 924 264 924 380 L 924 644 C 924 760 910 812.6 861.3 861.3 C 812.6 910 760 924 644 924 L 380 924 C 264 924 211.4 910 162.7 861.3 C 114 812.6 100 760 100 644 Z"/></svg>`))

// Icon renders the flat white-tile Dock/AppIcon mark or monochrome system-tray template mark.
func Icon(n int, tray bool) []byte {
	view := ui.NewTester(func(c *ui.Context) {
		t := ui.LightTheme()
		t.Background = ui.Transparent
		c.SetTheme(t)
		ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
			w := r.W
			if tray {
				p.Image(swiftWingTray, ui.Rect{X: w * .04, Y: w * .04, W: w * .92, H: w * .92}, ui.Contain)
				return
			}
			p.Image(dockSquircle, ui.Rect{X: 0, Y: 0, W: w, H: w}, ui.Contain)
			plane(p, w*.24, w*.24, w*.52, false)
		})
	}, n, n)
	var buf bytes.Buffer
	png.Encode(&buf, view.Image())
	return buf.Bytes()
}
