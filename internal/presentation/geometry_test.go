package presentation

import (
	"math"
	"testing"
)

func TestIntersectRect(t *testing.T) {
	row := Rect{X: 20, Y: 100, Width: 80, Height: 40}
	cases := []struct {
		name     string
		viewport Rect
		want     Rect
		visible  bool
	}{
		{"fully visible", Rect{Width: 200, Height: 200}, row, true},
		{"clipped on every side", Rect{X: 25, Y: 110, Width: 60, Height: 20},
			Rect{X: 25, Y: 110, Width: 60, Height: 20}, true},
		{"edge only", Rect{Y: 140, Width: 200, Height: 200}, Rect{}, false},
		{"offscreen", Rect{Y: 200, Width: 200, Height: 200}, Rect{}, false},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			got, visible := IntersectRect(row, test.viewport)
			if got != test.want || visible != test.visible {
				t.Errorf("intersection = %+v, %v; want %+v, %v", got, visible, test.want, test.visible)
			}
		})
	}
}

func TestFitSize(t *testing.T) {
	cases := []struct {
		name       string
		natural    Size
		maxWidth   float64
		maxHeight  float64
		wantWidth  float64
		wantHeight float64
	}{
		{name: "keeps small image", natural: Size{Width: 16, Height: 16}, maxWidth: 338, maxHeight: 64, wantWidth: 16, wantHeight: 16},
		{name: "limits height", natural: Size{Width: 480, Height: 310}, maxWidth: 338, maxHeight: 64, wantWidth: 480 * 64.0 / 310.0, wantHeight: 64},
		{name: "limits width", natural: Size{Width: 640, Height: 100}, maxWidth: 160, maxHeight: 64, wantWidth: 160, wantHeight: 25},
		{name: "unknown size fills square", natural: Size{}, maxWidth: 120, maxHeight: 64, wantWidth: 64, wantHeight: 64},
		{name: "minimum bounds", natural: Size{Width: 100, Height: 100}, maxWidth: 0, maxHeight: 0, wantWidth: 1, wantHeight: 1},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			got := FitSize(test.natural, test.maxWidth, test.maxHeight)
			if math.Abs(got.Width-test.wantWidth) > 1e-9 || math.Abs(got.Height-test.wantHeight) > 1e-9 {
				t.Errorf("FitSize = %+v, want %vx%v", got, test.wantWidth, test.wantHeight)
			}
		})
	}
}
