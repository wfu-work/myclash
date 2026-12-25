package desktop

import (
	_ "embed"
	"math"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"

	"myclash/internal/client"
)

func vector(s string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.7">` + s + `</svg>`))
}
func stroke(d string) *ui.SVG { return vector(`<path d="` + d + `"/>`) }

var (
	overview   = stroke("M3 5a2 2 0 0 1 2-2h4v8H3z M15 3h4a2 2 0 0 1 2 2v3h-6z M3 15h6v6H5a2 2 0 0 1-2-2z M15 12h6v7a2 2 0 0 1-2 2h-4z")
	nodes      = stroke("M12 8a3 3 0 1 0 0-6 3 3 0 1 0 0 6M5 21a3 3 0 1 0 0-6 3 3 0 1 0 0 6M19 21a3 3 0 1 0 0-6 3 3 0 1 0 0 6M12 8v3m-7 4v-2a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2v2")
	folders    = stroke("M4 20h16a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-9L9 4H4a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2ZM2 10h20")
	chart      = stroke("M2 12h5l3-9 4 18 3-9h5")
	list       = stroke("M7 2.5h8l5 5V19a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V5a2.5 2.5 0 0 1 3-2.5ZM14 3v5h5M8 12h8M8 16h6")
	gear       = stroke("M10 2h4l.9 2.5 2.2 1.1 2.7-.4 2 3.4-1.9 2.3v2.4l1.9 2.2-2 3.4-2.9-.5-2 1.2L14 22h-4l-.9-2.5-2.2-1.2-2.7.6-2-3.5 1.9-2.2v-2.4L2.2 8.6l2-3.5 2.7.6 2.2-1.2z M15.4 12a3.4 3.4 0 1 1-6.8 0 3.4 3.4 0 1 1 6.8 0")
	panel      = stroke("M4 4h16a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2ZM9 4v16M5 8h1m-1 3h1m-1 3h1")
	moon       = stroke("M21 13A9.2 9.2 0 1 1 11 3a7.3 7.3 0 0 0 10 10Z")
	sun        = stroke("M17 12a5 5 0 1 1-10 0 5 5 0 1 1 10 0M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M19 5l-1.5 1.5m-11 11L5 19")
	searchIcon = stroke("M18 10.5a7.5 7.5 0 1 1-15 0 7.5 7.5 0 1 1 15 0Zm-2 5.5 5 5")
	bell       = stroke("M5 10a7 7 0 1 1 14 0c0 3 1 5.3 2 7H3c1.3-2 2-4 2-7ZM10 20q2 3 4 0M12 2v1")
	right      = stroke("M9 6l6 6-6 6")
	down       = stroke("M6 9l6 6 6-6")
	expand     = stroke("M8 8l4-4 4 4m-8 8 4 4 4-4")
	power      = stroke("M12 2.5V12M6.5 5.7a9 9 0 1 0 11 0")
	clockIcon  = stroke("M21.5 12a9.5 9.5 0 1 1-19 0 9.5 9.5 0 1 1 19 0M12 6.5V12l3.5 2")
	globe      = stroke("M21.5 12a9.5 9.5 0 1 1-19 0 9.5 9.5 0 1 1 19 0M2.5 12h19M12 2.5q-8 9.5 0 19 8-9.5 0-19")
	rules      = stroke("m2.5 7.5 9.5-5 9.5 5-9.5 5zM2.5 12l9.5 5 9.5-5M2.5 16.5l9.5 5 9.5-5")
	shield     = stroke("M12 2q4 3 8.5 3v7c0 4-4.5 8.3-8.5 10-4-1.7-8.5-6-8.5-10V5Q8 5 12 2Z M9 12l2 2 4-4")
	upArrow    = stroke("M12 20V4M5.5 10.5 12 4l6.5 6.5")
	dnArrow    = stroke("M12 4v16m-6.5-6.5L12 20l6.5-6.5")
	cloud      = stroke("M7.5 18.5a5 5 0 0 1-1.2-9.9A6.6 6.6 0 0 1 19 10.5a4 4 0 1 1-1.2 8z")
	star       = stroke("m12 2 3.1 6.5 7 .9-5.2 5 1.3 7-6.2-3.3-6.2 3.3 1.3-7-5.2-5 7-.9z")
	check      = stroke("M5 12l5 5L20 6")
	closeIcon  = stroke("M6 6l12 12M6 18 18 6")
	plus       = stroke("M12 4v16M4 12h16")
	reload     = stroke("M21 10a9 9 0 0 0-15-5L3 8m0-5v5h5M3 14a9 9 0 0 0 15 5l3-3m0 5v-5h-5")
	speed      = stroke("M3 18a10 10 0 1 1 18 0H3ZM12 14l4.5-5")
	swap       = stroke("M3 8h17l-4-4m5 12H4l4 4")
	infoIcon   = stroke("M21.5 12a9.5 9.5 0 1 1-19 0 9.5 9.5 0 1 1 19 0M12 11v5M12 7.5v.1")
	copyIcon   = stroke("M10 8h9a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2h-9a2 2 0 0 1-2-2v-9a2 2 0 0 1 2-2ZM15 5V4a1 1 0 0 0-1-1H5a2 2 0 0 0-2 2v9a1 1 0 0 0 1 1h1")
	starOn     = vector(`<path fill="currentColor" d="m12 2 3.1 6.5 7 .9-5.2 5 1.3 7-6.2-3.3-6.2 3.3 1.3-7-5.2-5 7-.9z"/>`)
)

//go:embed land.txt
var land string
var mask = strings.Split(strings.TrimSpace(land), "\n")

const (
	swiftWingUpper = "M 741.46 258.49 A 16 16 0 0 0 726.45 231.62 L 196.44 357.75 A 26 26 0 0 0 189.25 405.44 L 429.46 547.16 A 22 22 0 0 0 456.19 543.77 Z"
	swiftWingLower = "M 792.38 297.55 A 16 16 0 0 0 765.51 282.54 L 480.23 567.81 A 22 22 0 0 0 476.84 594.54 L 618.56 834.75 A 26 26 0 0 0 666.25 827.56 Z"
	swiftWingTail  = "M 427.73 604.32 A 18 18 0 0 0 419.68 596.27 L 290.7 531.78 A 22 22 0 0 0 259.35 556.09 L 292.82 711.25 A 26 26 0 0 0 312.75 731.18 L 467.91 764.65 A 22 22 0 0 0 492.22 733.3 Z"
)

var (
	swiftWingColor = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="171 229 624 624"><path d="` + swiftWingUpper + `" fill="#1379FF"/><path d="` + swiftWingLower + `" fill="#1248B8"/><path d="` + swiftWingTail + `" fill="#45B0FF"/></svg>`))
	swiftWingWhite = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="171 229 624 624"><path d="` + swiftWingUpper + `" fill="#FFFFFF"/><path d="` + swiftWingLower + `" fill="#FFFFFF"/><path d="` + swiftWingTail + `" fill="#FFFFFF"/></svg>`))
	swiftWingTray  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="165 223 636 636"><path d="M 731.57 250 A 16 16 0 0 0 716.42 223.15 L 193.69 352.54 A 26 26 0 0 0 187.33 400.52 L 426.1 532.93 A 22 22 0 0 0 452.33 529.25 Z" fill="#000000"/><path d="M 800.85 307.58 A 16 16 0 0 0 774 292.43 L 494.75 571.67 A 22 22 0 0 0 491.07 597.9 L 623.48 836.67 A 26 26 0 0 0 671.46 830.31 Z" fill="#000000"/><path d="M 416.34 615.24 A 18 18 0 0 0 408.76 607.66 L 283.68 542.04 A 22 22 0 0 0 252.03 566.49 L 287.04 717.51 A 26 26 0 0 0 306.49 736.96 L 457.51 771.97 A 22 22 0 0 0 481.96 740.32 Z" fill="#000000"/></svg>`))
)

func plane(p *ui.Painter, x, y, w float32, white bool) {
	mark := swiftWingColor
	if white {
		mark = swiftWingWhite
	}
	p.Image(mark, ui.Rect{X: x, Y: y, W: w, H: w}, ui.Contain)
}

// Region labels come from the subscription, never an external geolocation request.
type region struct {
	city, code, match string
	lon, lat          float32
}

var regions = []region{
	{"香港", "hk", "香港|hong kong|hongkong|🇭🇰|HK", 114, 22},
	{"大阪", "jp", "大阪|osaka", 135, 35},
	{"东京", "jp", "东京|東京|tokyo", 140, 36},
	{"日本", "jp", "日本|japan|🇯🇵|JP", 139, 36},
	{"新加坡", "sg", "新加坡|狮城|singapore|🇸🇬|SG", 104, 1},
	{"西雅图", "us", "西雅图|seattle", -122, 48},
	{"纽约", "us", "纽约|new york", -74, 41},
	{"洛杉矶", "us", "洛杉矶|los angeles", -118, 34},
	{"美国", "us", "美国|美國|united states|🇺🇸|US|USA", -100, 38},
	{"英国", "gb", "英国|英國|伦敦|london|🇬🇧|GB|UK", 0, 51},
	{"德国", "de", "德国|德國|法兰克福|frankfurt|🇩🇪|DE", 9, 50},
	{"法国", "fr", "法国|法國|巴黎|paris|🇫🇷|FR", 2, 49},
	{"台湾", "tw", "台湾|台北|臺灣|🇹🇼|TW", 121, 24},
	{"韩国", "kr", "韩国|韓國|首尔|🇰🇷|KR", 127, 37},
	{"澳大利亚", "au", "澳大利亚|澳洲|悉尼|🇦🇺|AU", 151, -33},
	{"加拿大", "ca", "加拿大|canada|🇨🇦|CA", -105, 55},
	{"荷兰", "nl", "荷兰|阿姆斯特丹|🇳🇱|NL", 5, 52},
	{"印度", "in", "印度|india|🇮🇳", 78, 22},
}

func locate(name string) region {
	lower := strings.ToLower(name)
	tokens := " " + strings.Join(strings.FieldsFunc(strings.ToUpper(name), func(r rune) bool { return r < 'A' || r > 'Z' }), " ") + " "
	for _, v := range regions {
		for key := range strings.SplitSeq(v.match, "|") {
			if key[0] >= 'A' && key[0] <= 'Z' {
				if strings.Contains(tokens, " "+key+" ") {
					return v
				}
			} else if strings.Contains(lower, key) {
				return v
			}
		}
	}
	return region{}
}
func (f *frame) flag(name string, w float32) {
	r := locate(name)
	if svg := flags[r.code]; svg != nil {
		ui.Box(f.c).Size(w, w*.68).Shrink(0).Clip().Radius(3).Border(hairline, f.p.line).Draw(func(g *ui.Painter, b ui.Rect) { g.Image(svg, b, ui.Contain) })
	} else {
		f.icon(globe, w*.77, f.p.blue)
	}
}
func displayName(name string) string {
	if flags[locate(name).code] == nil {
		return name
	}
	trimmed := strings.TrimSpace(strings.TrimLeftFunc(name, func(r rune) bool { return unicode.IsSpace(r) || (r >= 0x1F1E6 && r <= 0x1F1FF) }))
	if trimmed == "" {
		return name
	}
	return trimmed
}

func dot(g *ui.Painter, x, y, d float32, col ui.Color) {
	g.Fill(ui.Rect{X: x - d/2, Y: y - d/2, W: d, H: d}, col, d/2)
}
func (f *frame) atlas(g *ui.Painter, r ui.Rect, dest region, welcome, connected, motion bool) {
	p := f.p
	scale := min(.65*r.W/558, r.H/226)
	left, top := r.X+.66*r.W-279*scale, r.Y+r.H*.5-101*scale
	water := ui.Hex("#79acfb")
	if p.dark {
		water = ui.Hex("#6188c4")
	}
	for j, row := range mask {
		for i, b := range row {
			if b == 'o' {
				dot(g, left+scale*(float32(i)*3.1+1), top+scale*(float32(j)*3.1+1), scale*2.15, water.Alpha(.56*min(1, float32(i)/22)))
			}
		}
	}
	point := func(lon, lat float32) (float32, float32) {
		return left + (lon+179)*1.55*scale, top + (80-lat)*1.55*scale
	}
	for _, xy := range [][2]float32{{-74, 41}, {-46, -23}, {-1, 52}, {13, 50}, {55, 25}, {103, 1}, {139, 35}, {151, -33}, {114, 22}} {
		x, y := point(xy[0], xy[1])
		dot(g, x, y, 6*scale, p.sheet)
		dot(g, x, y, 4.8*scale, p.blue.Alpha(.6))
	}
	if welcome {
		w := r.W * .09
		plane(g, r.X+.72*r.W-w, r.Y+.45*r.H-w/2, w, false)
		return
	}
	if !connected {
		return
	}
	if dest.city == "" {
		plane(g, r.X+.64*r.W, r.Y+r.H*.32, r.H*.32, false)
		return
	}
	// This arc is illustrative. Its starting point is not the user's location.
	x1, y1 := point(-122, 38)
	if dest.lon < -55 {
		x1, y1 = point(114, 22)
	}
	x2, y2 := point(dest.lon, dest.lat)
	cx, cy := (x1+x2)/2, min(y1, y2)-min(85*scale, float32(math.Abs(float64(x2-x1)))*.39)
	var trail ui.Path
	trail.MoveTo(x1, y1).QuadTo(cx, cy, x2, y2)
	g.StrokePath(&trail, 5, p.blue.Alpha(.09))
	g.StrokePath(&trail, 1.7, p.blue)
	phase := float32(0)
	if motion {
		phase = -float32(g.Now().UnixMilli()%1000) * .006
		g.After(100 * time.Millisecond)
	}
	trail.Dash(phase, 1, 5)
	g.StrokePath(&trail, 1.8, p.sheet.Alpha(.8))
	pin := func(x, y, d float32) {
		dot(g, x, y, 42*d, p.blue.Alpha(.10))
		dot(g, x, y, 26*d, p.blue.Alpha(.23))
		dot(g, x, y, 15*d, p.sheet)
		dot(g, x, y, 11*d, p.blue)
	}
	pin(x1, y1, .7*scale)
	pin(x2, y2, scale)
	const t, u = .61, .39
	px, py := u*u*x1+2*u*t*cx+t*t*x2, u*u*y1+2*u*t*cy+t*t*y2
	angle := float32(math.Atan2(float64(2*(cy-y1)*u+2*(y2-cy)*t), float64(x2-x1))*180/math.Pi) + 45
	g.Transform(ui.Rotation(angle), px, py, func() {
		plane(g, px-18*scale, py-18*scale, 36*scale, true)
		plane(g, px-16*scale, py-16*scale, 32*scale, false)
	})
	label := ui.Span{Text: dest.city, Size: f.typeSize(11), Color: p.blue}
	w, h := g.MeasureText(0, label)
	b := ui.Rect{X: x2 - w/2 - 9, Y: min(y2+14*scale, r.Y+r.H-h-9), W: w + 18, H: h + 6}
	g.Shadow(b, 6, 0, 1, 4, 0, p.blue.Alpha(.13))
	g.Fill(b, p.sheet, 6)
	g.RichText(b.X+9, b.Y+3, 0, label)
}

func (f *frame) traffic(g *ui.Painter, r ui.Rect, h []client.Sample, span int, hover float32) {
	p := f.p
	peak := int64(1)
	for _, s := range h {
		peak = max(peak, s.Up, s.Down)
	}
	for i := 0; i <= 4; i++ {
		y := r.Y + r.H*float32(i)/4
		var line ui.Path
		line.MoveTo(r.X, y).LineTo(r.X+r.W, y)
		if i < 4 {
			line.Dash(0, 3, 4)
		}
		g.StrokePath(&line, hairline, p.line)
	}
	if len(h) == 0 {
		return
	}
	last := h[len(h)-1].At
	xAt := func(i int) float32 {
		age := float32(len(h) - 1 - i)
		if !last.IsZero() {
			age = float32(last.Sub(h[i].At).Seconds())
		}
		return r.X + r.W*(1-age/float32(span))
	}
	for _, up := range []bool{false, true} {
		col := p.blue
		if up {
			col = p.teal
		}
		var path ui.Path
		dx := r.W / float32(span)
		x := max(r.X, xAt(0)-dx)
		y := r.Y + r.H
		path.MoveTo(x, y)
		for i, s := range h {
			v := s.Down
			if up {
				v = s.Up
			}
			next := r.Y + r.H*(1-.90*float32(v)/float32(peak))
			end := xAt(i)
			if end-x > 2.5*dx {
				path.LineTo(x, r.Y+r.H)
				x, y = end-dx, r.Y+r.H
				path.MoveTo(x, y)
			}
			mid := (x + end) * .5
			path.CubeTo(mid, y, mid, next, end, next)
			x = end
			y = next
		}
		g.StrokePath(&path, 1.85, col)
		path.LineTo(r.X+r.W, r.Y+r.H).Close()
		g.FillPathGradient(&path, ui.LinearGradient{From: col.Alpha(.25), To: col.Alpha(.015), Angle: 180})
	}
	if hover >= 0 && hover <= r.W {
		at := -1
		distance := r.W / float32(span)
		for i := range h {
			if d := float32(math.Abs(float64(xAt(i) - r.X - hover))); d < distance {
				distance = d
				at = i
			}
		}
		if at < 0 {
			return
		}
		x := r.X + hover
		g.Line(x, r.Y, x, r.Y+r.H, 1, p.muted.Alpha(.5))
		down := ui.Span{Text: "↓ " + bytesText(h[at].Down) + "/s", Size: f.typeSize(11), Color: p.blue}
		up := ui.Span{Text: "↑ " + bytesText(h[at].Up) + "/s", Size: f.typeSize(11), Color: p.teal}
		dw, dh := g.MeasureText(0, down)
		uw, uh := g.MeasureText(0, up)
		w := dw + uw + 36
		b := ui.Rect{X: max(r.X, min(x-w/2, r.X+r.W-w)), Y: r.Y, W: w, H: max(dh, uh) + 10}
		g.Shadow(b, 6, 0, 1, 5, 0, p.ink.Alpha(.13))
		g.Fill(b, p.sheet, 6)
		g.RichText(b.X+8, b.Y+5, 0, down)
		g.RichText(b.X+dw+28, b.Y+5, 0, up)
	}
}
