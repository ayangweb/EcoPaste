package desktopui

import (
	"context"
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
)

func TestPreviewPopoverAnchorsToSelectedRow(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{
			{ID: "one", Kind: "text", Title: "First clip", CreatedAt: time.Now()},
			{ID: "two", Kind: "text", Title: "Second clip", CreatedAt: time.Now()},
		},
		preview: presentation.HistoryPreview{
			Enabled: true,
			Kind:    "text",
			Title:   "First clip",
			Text:    "Preview body follows the selection",
		},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	app.Press("text:First clip")
	app.Key("space")
	// Preview loads asynchronously, so the popover can mount in its loading
	// state with the fallback label before the title arrives.
	app.WaitFor("id:history-preview-card >> text:First clip", 2*time.Second)
	card := app.WaitFor("id:history-preview", 2*time.Second)
	if card.Props.Role != core.RoleDialog {
		t.Fatalf("preview popover role = %v, want dialog", card.Props.Role)
	}
	if card.Props.Label != "First clip" {
		t.Fatalf("preview popover label = %q, want the preview title", card.Props.Label)
	}
	if card.Frame.Size.Width != previewPopoverWidth {
		t.Fatalf("preview popover width = %v, want %v", card.Frame.Size.Width, previewPopoverWidth)
	}

	checkCenteredOn := func(rowID string) {
		t.Helper()
		row := app.WaitFor("id:"+rowID, 2*time.Second)
		card := app.WaitFor("id:history-preview", 2*time.Second)
		rowCenter := row.Bounds().Origin.Y + row.Bounds().Size.Height/2
		cardCenter := card.Bounds().Origin.Y + card.Bounds().Size.Height/2
		if math.Abs(float64(rowCenter-cardCenter)) > 1 {
			t.Fatalf("preview popover center %v, want aligned with %s center %v", cardCenter, rowID, rowCenter)
		}
	}
	checkCenteredOn("history-row-one")
	firstY := card.Bounds().Origin.Y

	app.Key("down")
	app.WaitFor("text:Preview body follows the selection", 2*time.Second)
	if !app.Exists("id:history-preview") {
		t.Fatal("preview closed when moving to the next row")
	}
	checkCenteredOn("history-row-two")
	if secondY := app.Find("id:history-preview").Bounds().Origin.Y; secondY <= firstY {
		t.Fatalf("preview popover stayed at y=%v after selecting the next row", secondY)
	}
}

func TestPreviewPopoverDismissesOnPressOutside(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip", CreatedAt: time.Now()}},
		preview: presentation.HistoryPreview{
			Enabled: true,
			Kind:    "text",
			Title:   "First clip",
			Text:    "Preview body",
		},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	app.Press("text:First clip")
	app.Key("space")
	app.WaitFor("text:Preview body", 2*time.Second)
	app.Press("id:history-shortcuts")
	if app.Exists("id:history-preview") {
		t.Fatal("preview popover stayed open after pressing outside")
	}
}

func TestPreviewPopoverHidesWhenAnchorScrollsOut(t *testing.T) {
	var items []presentation.HistoryItem
	for i := 0; i < 40; i++ {
		items = append(items, presentation.HistoryItem{
			ID:        fmt.Sprintf("clip-%02d", i),
			Kind:      "text",
			Title:     fmt.Sprintf("Clip %02d", i),
			CreatedAt: time.Now(),
		})
	}
	history := &fakeHistory{
		items: items,
		preview: presentation.HistoryPreview{
			Enabled: true,
			Kind:    "text",
			Title:   "Clip 00",
			Text:    "Preview body",
		},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Clip 00", 2*time.Second)
	app.Press("text:Clip 00")
	app.Key("space")
	app.WaitFor("id:history-preview", 2*time.Second)
	app.Scroll("id:history-list", 700)
	app.WaitUntil(2*time.Second, func() bool {
		card := app.Find("id:history-preview")
		return card != nil && card.Style.Opacity == 0 && card.Props.PointerEvents == core.PointerEventsNone
	})
	if card := app.Find("id:history-preview"); card == nil || card.Style.Opacity != 0 || card.Props.PointerEvents != core.PointerEventsNone {
		t.Fatal("preview popover stayed visible after its row scrolled out of view")
	}
	app.Scroll("id:history-list", -900)
	app.WaitUntil(2*time.Second, func() bool {
		card := app.Find("id:history-preview")
		return card != nil && card.Style.Opacity != 0 && card.Props.PointerEvents != core.PointerEventsNone
	})
	if card := app.Find("id:history-preview"); card == nil || card.Style.Opacity == 0 {
		t.Fatal("preview popover did not return when its row came back into view")
	}
}

func TestPreviewPopoverContentMatchesMacOS(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "Preview title", CreatedAt: time.Now()}},
		preview: presentation.HistoryPreview{
			Enabled: true,
			Kind:    "text",
			Title:   "Preview title",
			Meta:    "Text · 9 B",
			Text:    "Preview body",
		},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Preview title", 2*time.Second)
	app.Press("text:Preview title")
	app.Key("space")
	app.WaitFor("id:history-preview-card", 2*time.Second)
	for _, id := range []string{
		"history-paste", "history-copy", "history-copy-plain", "history-note",
		"history-favorite", "history-pin", "history-delete", "history-preview-close",
	} {
		if app.Exists("id:" + id) {
			t.Fatalf("preview kept macOS-divergent chrome %q", id)
		}
	}
	title := app.WaitFor("id:history-preview-card >> text:Preview title", 2*time.Second)
	card := app.WaitFor("id:history-preview-card", 2*time.Second)
	if want := card.Bounds().Origin.X + previewCardBorder + previewCardPadding; title.Bounds().Origin.X != want {
		t.Fatalf("preview title x = %v, want card padding edge %v", title.Bounds().Origin.X, want)
	}
	meta := app.WaitFor("id:history-preview-card >> text:Text · 9 B", 2*time.Second)
	if meta.Bounds().Origin.X != title.Bounds().Origin.X {
		t.Fatalf("preview meta x = %v, want aligned with title %v", meta.Bounds().Origin.X, title.Bounds().Origin.X)
	}
	app.WaitFor("text:Preview body", 2*time.Second)
}

// previewOutlinePoint is a path point a popover chrome drawing traced, in
// canvas points.
type previewOutlinePoint struct{ x, y float64 }

// previewOutline reads back the path a preview chrome drawing traced: the
// points its path moved and lined to, the corner arcs, and every operation.
func previewOutline(d *core.Drawing) (points []previewOutlinePoint, arcs []core.DrawOp, ops []core.DrawOp) {
	if d == nil {
		return nil, nil, nil
	}
	for _, op := range d.Ops {
		switch op.Kind {
		case core.DrawMoveTo, core.DrawLineTo:
			points = append(points, previewOutlinePoint{float64(op.X), float64(op.Y)})
		case core.DrawArc:
			arcs = append(arcs, op)
		}
	}
	return points, arcs, d.Ops
}

func requirePreviewPoint(t *testing.T, got previewOutlinePoint, want previewOutlinePoint, label string) {
	t.Helper()
	if math.Abs(got.x-want.x) > 0.01 || math.Abs(got.y-want.y) > 0.01 {
		t.Fatalf("%s = (%.3f, %.3f), want (%.3f, %.3f)", label, got.x, got.y, want.x, want.y)
	}
}

func TestPreviewPopoverArrowBridgesToThePanel(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip", CreatedAt: time.Now()}},
		preview: presentation.HistoryPreview{
			Enabled: true,
			Kind:    "text",
			Title:   "First clip",
			Text:    "Preview body",
		},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	app.Press("text:First clip")
	app.Key("space")
	card := app.WaitFor("id:history-preview-card", 2*time.Second)
	app.WaitFor("id:history-preview-chrome", 2*time.Second)
	cardBounds := card.Bounds()
	row := app.Find("id:history-row-one")
	rowBounds := row.Bounds()
	rowCenter := float64(rowBounds.Origin.Y + rowBounds.Size.Height/2)

	// The chrome spans the card's box plus the arrow on the side facing the
	// panel, and its outline holds a single tip centered on the selected row.
	type chromeSnapshot struct {
		bounds      core.Bounds
		points      []previewOutlinePoint
		ops         []core.DrawOp
		tipY        float64
		arrowOnLeft bool
	}
	snapshot := func() (chromeSnapshot, bool) {
		current := app.Find("id:history-preview-chrome")
		if current == nil {
			return chromeSnapshot{}, false
		}
		points, arcs, ops := previewOutline(current.Drawing)
		if len(points) != 8 || len(arcs) != 4 {
			return chromeSnapshot{}, false
		}
		bounds := current.Bounds()
		arrowOnLeft := float64(bounds.Origin.X) < float64(cardBounds.Origin.X)
		tipY := float64(bounds.Origin.Y) + points[3].y
		if arrowOnLeft {
			tipY = float64(bounds.Origin.Y) + points[5].y
		}
		return chromeSnapshot{bounds: bounds, points: points, ops: ops, tipY: tipY, arrowOnLeft: arrowOnLeft}, true
	}
	app.WaitUntil(2*time.Second, func() bool {
		snap, ok := snapshot()
		return ok && math.Abs(snap.tipY-rowCenter) <= 1
	})
	snap, ok := snapshot()
	if !ok {
		t.Fatal("preview chrome did not trace one closed outline of 8 points and 4 corner arcs")
	}
	chromeBounds := snap.bounds
	if got, want := float64(chromeBounds.Size.Width), float64(previewPopoverWidth+previewArrowLength); got != want {
		t.Fatalf("preview chrome width = %v, want the card and its arrow %v", got, want)
	}
	if float64(chromeBounds.Origin.Y) != float64(cardBounds.Origin.Y) || float64(chromeBounds.Size.Height) != float64(cardBounds.Size.Height) {
		t.Fatalf("preview chrome box = %v..%v, want the card's %v..%v",
			chromeBounds.Origin.Y, chromeBounds.Size.Height, cardBounds.Origin.Y, cardBounds.Size.Height)
	}
	if snap.arrowOnLeft {
		if gap := float64(cardBounds.Origin.X - chromeBounds.Origin.X); gap != float64(previewArrowLength) {
			t.Fatalf("arrow length = %v, want %v", gap, previewArrowLength)
		}
	} else {
		if chromeBounds.Origin.X != cardBounds.Origin.X {
			t.Fatalf("preview chrome x = %v, want the card's left edge %v", chromeBounds.Origin.X, cardBounds.Origin.X)
		}
		if tip := float64(chromeBounds.Origin.X + chromeBounds.Size.Width); tip != float64(cardBounds.Origin.X+cardBounds.Size.Width+previewArrowLength) {
			t.Fatalf("arrow tip = %v, want one arrow length past the card", tip)
		}
	}
	if math.Abs(snap.tipY-rowCenter) > 1 {
		t.Fatalf("arrow tip y = %v, want the selected row center %v", snap.tipY, rowCenter)
	}
	// One path: filled with the card's surface and stroked with the hairline
	// border around the whole silhouette, arrow included.
	var (
		fillColor, strokeColor   core.Color
		strokeWidth              float32
		mitered, filled, stroked bool
	)
	for _, op := range snap.ops {
		switch op.Kind {
		case core.DrawFillColor:
			fillColor = op.Color
		case core.DrawFill:
			filled = fillColor != 0
		case core.DrawStrokeColor:
			strokeColor = op.Color
		case core.DrawLineWidth:
			strokeWidth = op.W
		case core.DrawLineJoin:
			mitered = op.Join() == core.JoinMiter
		case core.DrawStroke:
			stroked = strokeColor != 0 && strokeColor != fillColor && strokeWidth == previewCardBorder && mitered
		}
	}
	if !filled || !stroked {
		t.Fatalf("preview chrome filled = %v, stroked = %v, want its surface filled and a 1pt mitered border stroked around it", filled, stroked)
	}
}

// TestPreviewPopoverOutlineTurnsTheBorderIntoTheArrow checks the geometry of
// the merged silhouette: the card's border runs to the arrow's base corners,
// turns along the arrow's slanted edges to its tip and back, and the stroke
// covers the silhouette exactly (inset by half the 1pt border, mitered).
func TestPreviewPopoverOutlineTurnsTheBorderIntoTheArrow(t *testing.T) {
	const height, arrowY = 200.0, 96.0
	width := float64(previewPopoverWidth + previewArrowLength)
	inset := float64(previewCardBorder) / 2
	half := float64(previewArrowHeight) / 2
	length := float64(previewArrowLength)
	diagonal := math.Hypot(length, half)
	sin, cos := half/diagonal, length/diagonal
	tipInset := inset / sin
	baseHalf := half - inset*(1-sin)/cos
	radius := float64(previewCardRadius) - inset

	cases := []struct {
		name      string
		placement core.Placement
		cardLeft  float64
		tip       float64
	}{
		{name: "arrow on the right", placement: core.PlaceLeft, cardLeft: 0, tip: width - tipInset},
		{name: "arrow on the left", placement: core.PlaceRight, cardLeft: length, tip: tipInset},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := core.NewDrawing(nil)
			previewPopoverOutline(d, float32(width), height, tc.placement, arrowY)
			points, arcs, _ := previewOutline(d)
			if len(points) != 8 {
				t.Fatalf("outline traced %d points, want 8: %+v", len(points), points)
			}
			if len(arcs) != 4 {
				t.Fatalf("outline traced %d corner arcs, want 4", len(arcs))
			}
			for i, arc := range arcs {
				wantAngles := [4][2]float64{{-math.Pi / 2, 0}, {0, math.Pi / 2}, {math.Pi / 2, math.Pi}, {math.Pi, 3 * math.Pi / 2}}[i]
				if float64(arc.R()) != radius || math.Abs(float64(arc.A0())-wantAngles[0]) > 0.01 || math.Abs(float64(arc.A1())-wantAngles[1]) > 0.01 {
					t.Fatalf("corner arc %d = radius %v from %v to %v, want radius %v from %v to %v",
						i, arc.R(), arc.A0(), arc.A1(), radius, wantAngles[0], wantAngles[1])
				}
			}
			left, right := tc.cardLeft+inset, tc.cardLeft+float64(previewPopoverWidth)-inset
			y0, y1 := inset, height-inset
			topLeft := previewOutlinePoint{left + radius, y0}
			topRight := previewOutlinePoint{right - radius, y0}
			bottomLeft := previewOutlinePoint{left + radius, y1}
			requirePreviewPoint(t, points[0], topLeft, "outline start")
			requirePreviewPoint(t, points[1], topRight, "top edge")
			if tc.placement == core.PlaceLeft {
				requirePreviewPoint(t, points[2], previewOutlinePoint{right, arrowY - baseHalf}, "arrow upper base")
				requirePreviewPoint(t, points[3], previewOutlinePoint{tc.tip, arrowY}, "arrow tip")
				requirePreviewPoint(t, points[4], previewOutlinePoint{right, arrowY + baseHalf}, "arrow lower base")
				requirePreviewPoint(t, points[5], previewOutlinePoint{right, y1 - radius}, "right edge")
				requirePreviewPoint(t, points[6], bottomLeft, "bottom edge")
				requirePreviewPoint(t, points[7], previewOutlinePoint{left, y0 + radius}, "left edge")
			} else {
				requirePreviewPoint(t, points[2], previewOutlinePoint{right, y1 - radius}, "right edge")
				requirePreviewPoint(t, points[3], bottomLeft, "bottom edge")
				requirePreviewPoint(t, points[4], previewOutlinePoint{left, arrowY + baseHalf}, "arrow lower base")
				requirePreviewPoint(t, points[5], previewOutlinePoint{tc.tip, arrowY}, "arrow tip")
				requirePreviewPoint(t, points[6], previewOutlinePoint{left, arrowY - baseHalf}, "arrow upper base")
				requirePreviewPoint(t, points[7], previewOutlinePoint{left, y0 + radius}, "left edge")
			}
		})
	}
}

func TestPreviewPopoverOffsetsByOneArrowLengthPastThePanel(t *testing.T) {
	if got := previewPopoverOffsetFor(core.PlaceRight); got != 39 {
		t.Fatalf("right offset = %v, want 39 (1 border + 10 list + 16 trailing + 12 arrow)", got)
	}
	if got := previewPopoverOffsetFor(core.PlaceLeft); got != 28 {
		t.Fatalf("left offset = %v, want 28 (1 border + 10 list + 5 leading + 12 arrow)", got)
	}
}

func TestPreviewPopoverMaxHeightFitsDisplayWorkArea(t *testing.T) {
	cases := []struct {
		name          string
		visibleHeight float64
		want          float64
	}{
		{name: "unknown display keeps macOS cap", visibleHeight: 0, want: previewCardMaxHeight},
		{name: "tall display keeps macOS cap", visibleHeight: 1200, want: previewCardMaxHeight},
		{name: "short work area leaves screen margin", visibleHeight: 500, want: 428},
		{name: "tiny work area keeps image floor", visibleHeight: 200, want: previewImageMinHeight},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := previewPopoverMaxHeightFor(tc.visibleHeight); got != tc.want {
				t.Fatalf("previewPopoverMaxHeightFor(%v) = %v, want %v", tc.visibleHeight, got, tc.want)
			}
		})
	}
}

type gatedPreviewHistory struct {
	*fakeHistory
	gate chan struct{}
}

func (h *gatedPreviewHistory) Preview(ctx context.Context, id string) (presentation.HistoryPreview, error) {
	select {
	case <-h.gate:
	case <-ctx.Done():
		return presentation.HistoryPreview{}, ctx.Err()
	}
	return h.fakeHistory.Preview(ctx, id)
}

func TestPreviewOverlayKeepsFocusWhenContentLoads(t *testing.T) {
	history := &gatedPreviewHistory{
		fakeHistory: &fakeHistory{
			items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip", CreatedAt: time.Now()}},
			preview: presentation.HistoryPreview{
				Enabled: true,
				Kind:    "text",
				Title:   "First clip",
				Text:    "Preview body",
			},
		},
		gate: make(chan struct{}),
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	app.Key("space")
	app.WaitFor("id:history-preview", 2*time.Second)
	overlay := app.Find("id:history-preview")
	if overlay == nil || !overlay.Focused {
		t.Fatal("preview did not take keyboard focus while loading")
	}
	node := overlay.ID
	close(history.gate)
	app.WaitFor("text:Preview body", 2*time.Second)
	overlay = app.Find("id:history-preview")
	if overlay == nil || !overlay.Focused {
		t.Fatal("preview lost keyboard focus when its content loaded")
	}
	if overlay.ID != node {
		t.Fatal("preview overlay was rebuilt when its content loaded")
	}
	app.Key("mod+c")
	waitForCopy(t, app, history.fakeHistory, "one", nil)
}
