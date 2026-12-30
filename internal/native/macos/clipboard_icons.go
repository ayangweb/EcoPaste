//go:build darwin

package macos

import (
	"math"
	"sync"

	letsicons "github.com/ayangweb/nsgo-iconify/icons/lets-icons"
	"github.com/ayangweb/nsgo-iconify/icons/tabler"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/core"
)

// The clipboard panel's functional icons use Tabler, except for the window
// pin: Lets Icons' pin has the more familiar pushpin silhouette. Both sets use
// a 24×24 grid and a 2px stroke, so the toolbar keeps one line weight.
type clipboardIcon string

const (
	clipboardIconPin          clipboardIcon = "pin"
	clipboardIconPinFilled    clipboardIcon = "pin-filled"
	clipboardIconFilter       clipboardIcon = "filter"
	clipboardIconSettings     clipboardIcon = "settings"
	clipboardIconTrash        clipboardIcon = "trash"
	clipboardIconMultiSelect  clipboardIcon = "square-check"
	clipboardIconSelectAll    clipboardIcon = "list-check"
	clipboardIconSwitch       clipboardIcon = "switch-horizontal"
	clipboardIconDots         clipboardIcon = "Dots"
	clipboardIconKeyboard     clipboardIcon = "keyboard"
	clipboardIconPlus         clipboardIcon = "plus"
	clipboardIconStar         clipboardIcon = "star"
	clipboardIconStarFilled   clipboardIcon = "star-filled"
	clipboardIconCopy         clipboardIcon = "copy"
	clipboardIconClipboard    clipboardIcon = "clipboard"
	clipboardIconFileText     clipboardIcon = "file-text"
	clipboardIconFolder       clipboardIcon = "folder"
	clipboardIconFolderOpen   clipboardIcon = "folder-open"
	clipboardIconExternalLink clipboardIcon = "external-link"
	clipboardIconMail         clipboardIcon = "mail"
	clipboardIconPhoto        clipboardIcon = "photo"
	clipboardIconPhotoDown    clipboardIcon = "photo-down"
	clipboardIconFiles        clipboardIcon = "files"
	clipboardIconPalette      clipboardIcon = "palette"
	clipboardIconNote         clipboardIcon = "note"
	clipboardIconPencil       clipboardIcon = "pencil"
	clipboardIconX            clipboardIcon = "x"
	clipboardIconArrowRight   clipboardIcon = "arrow-right"
)

const (
	panelToolbarIconSize = 16.0
	panelNavIconSize     = 16.0
	panelMenuIconSize    = 16.0
	panelNoticeIconSize  = 13.0
	panelNoticeArrowSize = 14.0
)

var clipboardIconSources = map[clipboardIcon]func() *core.SVG{
	clipboardIconPin:          letsicons.Pin,
	clipboardIconPinFilled:    letsicons.PinFill,
	clipboardIconFilter:       tabler.Filter,
	clipboardIconSettings:     tabler.Settings,
	clipboardIconTrash:        tabler.Trash,
	clipboardIconMultiSelect:  tabler.SquareCheck,
	clipboardIconSelectAll:    tabler.ListCheck,
	clipboardIconSwitch:       tabler.SwitchHorizontal,
	clipboardIconDots:         tabler.Dots,
	clipboardIconKeyboard:     tabler.Keyboard,
	clipboardIconPlus:         tabler.Plus,
	clipboardIconStar:         tabler.Star,
	clipboardIconStarFilled:   tabler.StarFilled,
	clipboardIconCopy:         tabler.Copy,
	clipboardIconClipboard:    tabler.Clipboard,
	clipboardIconFileText:     tabler.FileText,
	clipboardIconFolder:       tabler.Folder,
	clipboardIconFolderOpen:   tabler.FolderOpen,
	clipboardIconExternalLink: tabler.ExternalLink,
	clipboardIconMail:         tabler.Mail,
	clipboardIconPhoto:        tabler.Photo,
	clipboardIconPhotoDown:    tabler.PhotoDown,
	clipboardIconFiles:        tabler.Files,
	clipboardIconPalette:      tabler.Palette,
	clipboardIconNote:         tabler.Note,
	clipboardIconPencil:       tabler.Pencil,
	clipboardIconX:            tabler.X,
	clipboardIconArrowRight:   tabler.ArrowRight,
}

type clipboardIconKey struct {
	icon clipboardIcon
	size float64
}

var (
	clipboardIconMu     sync.Mutex
	clipboardIconImages = map[clipboardIconKey]objc.ID{}
)

// clipboardIconImage returns a cached template image for icon. AppKit tints
// template images with the button's content tint or the menu's label color,
// so one image serves both themes and every interaction state.
func clipboardIconImage(icon clipboardIcon, size float64) objc.ID {
	key := clipboardIconKey{icon: icon, size: size}
	clipboardIconMu.Lock()
	cached := clipboardIconImages[key]
	clipboardIconMu.Unlock()
	if cached != 0 {
		return cached
	}
	source := clipboardIconSources[icon]
	if source == nil || size <= 0 {
		return 0
	}
	var rendered objc.ID
	onMain(func() { rendered = svgIconImage(source(), size) })
	if rendered == 0 {
		return 0
	}
	clipboardIconMu.Lock()
	if cached = clipboardIconImages[key]; cached != 0 {
		clipboardIconMu.Unlock()
		rendered.Send(sel("release"))
		return cached
	}
	clipboardIconImages[key] = rendered
	clipboardIconMu.Unlock()
	return rendered
}

// svgIconImage renders an SVG at size points with 1x and 2x representations.
func svgIconImage(svg *core.SVG, size float64) objc.ID {
	if svg == nil || size <= 0 {
		return 0
	}
	image := objc.ID(class("NSImage")).Send(sel("alloc")).Send(sel("initWithSize:"),
		CGSize{Width: size, Height: size})
	if image == 0 {
		return 0
	}
	added := false
	for _, scale := range []float64{1, 2} {
		rep := svgIconRep(svg, size, scale)
		if rep == 0 {
			continue
		}
		image.Send(sel("addRepresentation:"), rep)
		rep.Send(sel("release"))
		added = true
	}
	if !added {
		image.Send(sel("release"))
		return 0
	}
	image.Send(sel("setTemplate:"), true)
	return image
}

func svgIconRep(svg *core.SVG, size, scale float64) objc.ID {
	edge := int(math.Round(size * scale))
	if edge <= 0 {
		return 0
	}
	rep := objc.ID(class("NSBitmapImageRep")).Send(sel("alloc")).Send(
		sel("initWithBitmapDataPlanes:pixelsWide:pixelsHigh:bitsPerSample:samplesPerPixel:hasAlpha:isPlanar:colorSpaceName:bytesPerRow:bitsPerPixel:"),
		objc.ID(0), int64(edge), int64(edge), int64(8), int64(4), true, false,
		nsString("NSDeviceRGBColorSpace"), int64(0), int64(0))
	if rep == 0 {
		return 0
	}
	rep.Send(sel("setSize:"), CGSize{Width: size, Height: size})
	context := objc.ID(class("NSGraphicsContext")).Send(sel("graphicsContextWithBitmapImageRep:"), rep)
	if context == 0 {
		rep.Send(sel("release"))
		return 0
	}
	objc.ID(class("NSGraphicsContext")).Send(sel("saveGraphicsState"))
	objc.ID(class("NSGraphicsContext")).Send(sel("setCurrentContext:"), context)
	drawIconSVG(svg, size)
	objc.ID(class("NSGraphicsContext")).Send(sel("restoreGraphicsState"))
	return rep
}

// drawIconSVG plays the SVG's drawing operations into the current AppKit
// context. The operations are a small path-only subset: every Tabler UI icon
// the panel uses records lines, cubic curves and one fill or stroke.
func drawIconSVG(svg *core.SVG, size float64) {
	drawing := core.NewDrawing(nil)
	svg.Draw(drawing, core.Size{Width: core.Points(size), Height: core.Points(size)}, core.RGB(0x000000))
	painter := iconPainter{
		size:      size,
		matrix:    identityIconTransform(),
		fill:      core.RGB(0x000000),
		stroke:    core.RGB(0x000000),
		lineWidth: 1,
		alpha:     1,
	}
	for _, op := range drawing.Ops {
		painter.draw(op)
	}
}

// iconTransform mirrors CGAffineTransform's column order. Points are mapped
// through it and then flipped into AppKit's bottom-left drawing space.
type iconTransform struct {
	a, b, c, d, tx, ty float64
}

func identityIconTransform() iconTransform { return iconTransform{a: 1, d: 1} }

func (m iconTransform) concat(n iconTransform) iconTransform {
	return iconTransform{
		a:  m.a*n.a + m.c*n.b,
		b:  m.b*n.a + m.d*n.b,
		c:  m.a*n.c + m.c*n.d,
		d:  m.b*n.c + m.d*n.d,
		tx: m.a*n.tx + m.c*n.ty + m.tx,
		ty: m.b*n.tx + m.d*n.ty + m.ty,
	}
}

func (m iconTransform) scaleFactor() float64 {
	factor := math.Sqrt(math.Abs(m.a*m.d - m.b*m.c))
	if factor <= 0 || math.IsNaN(factor) || math.IsInf(factor, 0) {
		return 1
	}
	return factor
}

type iconPainterState struct {
	matrix    iconTransform
	fill      core.Color
	stroke    core.Color
	lineWidth float64
	alpha     float64
	cap       int64
	join      int64
}

type iconPainter struct {
	size      float64
	matrix    iconTransform
	fill      core.Color
	stroke    core.Color
	lineWidth float64
	alpha     float64
	cap       int64
	join      int64
	stack     []iconPainterState
	path      objc.ID
	current   CGPoint
	start     CGPoint
	hasPoint  bool
}

func (p *iconPainter) point(x, y float32) CGPoint {
	tx := p.matrix.a*float64(x) + p.matrix.c*float64(y) + p.matrix.tx
	ty := p.matrix.b*float64(x) + p.matrix.d*float64(y) + p.matrix.ty
	return CGPoint{X: tx, Y: p.size - ty}
}

func (p *iconPainter) newPath() {
	p.path = objc.ID(class("NSBezierPath")).Send(sel("bezierPath"))
}

func (p *iconPainter) draw(op core.DrawOp) {
	switch op.Kind {
	case core.DrawSave:
		p.stack = append(p.stack, iconPainterState{
			matrix: p.matrix, fill: p.fill, stroke: p.stroke,
			lineWidth: p.lineWidth, alpha: p.alpha,
			cap: p.cap, join: p.join,
		})
		objc.ID(class("NSGraphicsContext")).Send(sel("saveGraphicsState"))
	case core.DrawRestore:
		objc.ID(class("NSGraphicsContext")).Send(sel("restoreGraphicsState"))
		if n := len(p.stack); n > 0 {
			state := p.stack[n-1]
			p.stack = p.stack[:n-1]
			p.matrix, p.fill, p.stroke = state.matrix, state.fill, state.stroke
			p.lineWidth, p.alpha = state.lineWidth, state.alpha
			p.cap, p.join = state.cap, state.join
		}
	case core.DrawTranslate:
		p.matrix = p.matrix.concat(iconTransform{a: 1, d: 1, tx: float64(op.X), ty: float64(op.Y)})
	case core.DrawScale:
		p.matrix = p.matrix.concat(iconTransform{a: float64(op.X), d: float64(op.Y)})
	case core.DrawRotate:
		sin, cos := math.Sincos(float64(op.A))
		p.matrix = p.matrix.concat(iconTransform{a: cos, b: sin, c: -sin, d: cos})
	case core.DrawTransform:
		p.matrix = p.matrix.concat(iconTransform{
			a: float64(op.X1), b: float64(op.Y1), c: float64(op.X2),
			d: float64(op.Y2), tx: float64(op.X), ty: float64(op.Y),
		})
	case core.DrawSetTransform:
		p.matrix = iconTransform{
			a: float64(op.X1), b: float64(op.Y1), c: float64(op.X2),
			d: float64(op.Y2), tx: float64(op.X), ty: float64(op.Y),
		}
	case core.DrawBeginPath:
		p.newPath()
		p.hasPoint = false
	case core.DrawMoveTo:
		p.ensurePath()
		p.current = p.point(op.X, op.Y)
		p.start = p.current
		p.hasPoint = true
		p.path.Send(sel("moveToPoint:"), p.current)
	case core.DrawLineTo:
		p.ensurePath()
		p.current = p.point(op.X, op.Y)
		p.hasPoint = true
		p.path.Send(sel("lineToPoint:"), p.current)
	case core.DrawQuadTo:
		p.ensurePath()
		if !p.hasPoint {
			p.current = p.point(op.X, op.Y)
			p.hasPoint = true
			p.path.Send(sel("moveToPoint:"), p.current)
			return
		}
		control := p.point(op.X1, op.Y1)
		end := p.point(op.X, op.Y)
		c1 := CGPoint{
			X: p.current.X + 2*(control.X-p.current.X)/3,
			Y: p.current.Y + 2*(control.Y-p.current.Y)/3,
		}
		c2 := CGPoint{
			X: end.X + 2*(control.X-end.X)/3,
			Y: end.Y + 2*(control.Y-end.Y)/3,
		}
		p.path.Send(sel("curveToPoint:controlPoint1:controlPoint2:"), end, c1, c2)
		p.current = end
	case core.DrawCubicTo:
		p.ensurePath()
		c1 := p.point(op.X1, op.Y1)
		c2 := p.point(op.X2, op.Y2)
		end := p.point(op.X, op.Y)
		p.path.Send(sel("curveToPoint:controlPoint1:controlPoint2:"), end, c1, c2)
		p.current = end
		p.hasPoint = true
	case core.DrawClosePath:
		if p.path != 0 {
			p.path.Send(sel("closePath"))
			p.current = p.start
		}
	case core.DrawFill:
		p.ensurePath()
		nsColor(p.fill, p.alpha).Send(sel("setFill"))
		p.path.Send(sel("setWindingRule:"), windingRule(op.EvenOdd))
		p.path.Send(sel("fill"))
	case core.DrawStroke:
		p.ensurePath()
		nsColor(p.stroke, p.alpha).Send(sel("setStroke"))
		p.path.Send(sel("setLineWidth:"), p.lineWidth*p.matrix.scaleFactor())
		p.path.Send(sel("setLineCapStyle:"), p.cap)
		p.path.Send(sel("setLineJoinStyle:"), p.join)
		p.path.Send(sel("stroke"))
	case core.DrawClip:
		p.ensurePath()
		p.path.Send(sel("setWindingRule:"), windingRule(op.EvenOdd))
		p.path.Send(sel("addClip"))
	case core.DrawFillColor:
		p.fill = op.Color
	case core.DrawStrokeColor:
		p.stroke = op.Color
	case core.DrawLineWidth:
		p.lineWidth = float64(op.W)
	case core.DrawLineCap:
		p.cap = int64(op.Cap)
	case core.DrawLineJoin:
		p.join = int64(op.Join)
	case core.DrawAlpha:
		p.alpha = float64(op.A)
	}
}

func windingRule(evenOdd bool) int64 {
	if evenOdd {
		return 1
	}
	return 0
}

func (p *iconPainter) ensurePath() {
	if p.path == 0 {
		p.newPath()
	}
}

func nsColor(color core.Color, alpha float64) objc.ID {
	r, g, b, a := color.Components()
	if color == 0 {
		r, g, b, a = 0, 0, 0, 1
	}
	return objc.ID(classNSColor).Send(sel("colorWithSRGBRed:green:blue:alpha:"),
		r, g, b, a*alpha)
}
