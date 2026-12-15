//go:build darwin

package macos

import (
	"math"
	"strconv"
	"strings"
)

// rowGradient is one parsed CSS gradient. AppKit can draw linear and radial
// gradients natively; conic, repeating and the newer color spaces stay
// unrendered so the parser does not grow a full CSS engine.
type rowGradient struct {
	kind    rowGradientKind
	angle   float64 // CSS degrees: 0 points up and 90 points right
	centerX float64 // CSS relative center, 0...1 from the top-left corner
	centerY float64
	stops   []rowColor
}

type rowGradientKind int

const (
	gradientLinear rowGradientKind = iota
	gradientRadial
)

// gradientDirections maps CSS corner and side keywords to their angle. The
// swatch is square, so corner keywords are exact multiples of 45 degrees.
var gradientDirections = map[string]float64{
	"to top":          0,
	"to top right":    45,
	"to right":        90,
	"to bottom right": 135,
	"to bottom":       180,
	"to bottom left":  225,
	"to left":         270,
	"to top left":     315,
}

// parseRowGradient parses linear-gradient and radial-gradient, the two forms
// NSGradient draws natively. Color stop positions are accepted but dropped:
// the marker is 20pt wide, where evenly spaced stops read identically.
func parseRowGradient(value string) (rowGradient, bool) {
	lower := strings.ToLower(value)
	switch {
	case strings.HasPrefix(lower, "linear-gradient(") && strings.HasSuffix(lower, ")"):
		return parseGradientBody(value, gradientLinear)
	case strings.HasPrefix(lower, "radial-gradient(") && strings.HasSuffix(lower, ")"):
		return parseGradientBody(value, gradientRadial)
	default:
		return rowGradient{}, false
	}
}

func parseGradientBody(value string, kind rowGradientKind) (rowGradient, bool) {
	body := value[strings.IndexByte(value, '(')+1 : len(value)-1]
	arguments := splitGradientArguments(body)
	if len(arguments) < 2 {
		return rowGradient{}, false
	}
	gradient := rowGradient{kind: kind, centerX: 0.5, centerY: 0.5}
	stops := arguments
	if kind == gradientLinear {
		gradient.angle = 180
		if angle, ok := parseGradientAngle(arguments[0]); ok {
			gradient.angle = angle
			stops = arguments[1:]
		}
	} else if center, ok := parseRadialCenter(arguments[0]); ok {
		gradient.centerX, gradient.centerY = center[0], center[1]
		stops = arguments[1:]
	}
	if len(stops) < 2 {
		return rowGradient{}, false
	}
	for _, stop := range stops {
		color, ok := parseGradientStop(stop)
		if !ok {
			return rowGradient{}, false
		}
		gradient.stops = append(gradient.stops, color)
	}
	return gradient, true
}

// splitGradientArguments splits the argument list on top-level commas, so
// rgb() and nested color functions keep their own separators.
func splitGradientArguments(body string) []string {
	var arguments []string
	depth, start := 0, 0
	for index, r := range body {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				arguments = append(arguments, strings.TrimSpace(body[start:index]))
				start = index + 1
			}
		}
	}
	return append(arguments, strings.TrimSpace(body[start:]))
}

func parseGradientAngle(value string) (float64, bool) {
	lower := strings.ToLower(strings.TrimSpace(value))
	if direction, ok := gradientDirections[lower]; ok {
		return direction, true
	}
	units := []struct {
		suffix string
		factor float64
	}{
		{"deg", 1},
		{"grad", 0.9},
		{"rad", 180 / math.Pi},
		{"turn", 360},
	}
	for _, unit := range units {
		if !strings.HasSuffix(lower, unit.suffix) {
			continue
		}
		number, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(lower, unit.suffix)), 64)
		if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
			return 0, false
		}
		angle := math.Mod(number*unit.factor, 360)
		if angle < 0 {
			angle += 360
		}
		return angle, true
	}
	return 0, false
}

// parseGradientStop drops trailing length or percentage positions. The color
// itself is whatever parseRowColor accepts, so stops share the solid parser.
func parseGradientStop(value string) (rowColor, bool) {
	value = strings.TrimSpace(value)
	for {
		index := strings.LastIndexByte(value, ' ')
		if index < 0 {
			break
		}
		if !isGradientStopPosition(strings.TrimSpace(value[index+1:])) {
			break
		}
		value = strings.TrimSpace(value[:index])
	}
	return parseRowColor(value)
}

func isGradientStopPosition(token string) bool {
	lower := strings.ToLower(token)
	for _, suffix := range []string{"%", "px", "pt", "em", "rem"} {
		if !strings.HasSuffix(lower, suffix) {
			continue
		}
		_, err := strconv.ParseFloat(strings.TrimSuffix(lower, suffix), 64)
		return err == nil
	}
	return false
}

// parseRadialCenter reads the "shape size at position" prelude. Shape and
// size keywords are ignored because NSGradient always fits the ellipse to the
// swatch; only the position moves the center.
func parseRadialCenter(value string) ([2]float64, bool) {
	tokens := strings.Fields(strings.ToLower(strings.TrimSpace(value)))
	if len(tokens) == 0 {
		return [2]float64{}, false
	}
	position := tokens
	if index := indexOfToken(tokens, "at"); index >= 0 {
		position = tokens[index+1:]
		if len(position) == 0 || len(position) > 2 {
			return [2]float64{}, false
		}
	} else {
		for _, token := range tokens {
			if !isRadialShapeToken(token) {
				return [2]float64{}, false
			}
		}
		return [2]float64{0.5, 0.5}, true
	}
	x, okX := parseRadialAxis(position[0], true)
	y, okY := 0.5, true
	if len(position) == 2 {
		y, okY = parseRadialAxis(position[1], false)
	}
	if !okX || !okY {
		return [2]float64{}, false
	}
	return [2]float64{x, y}, true
}

func indexOfToken(tokens []string, want string) int {
	for index, token := range tokens {
		if token == want {
			return index
		}
	}
	return -1
}

func isRadialShapeToken(token string) bool {
	switch token {
	case "circle", "ellipse", "closest-side", "closest-corner", "farthest-side", "farthest-corner":
		return true
	}
	return false
}

func parseRadialAxis(token string, horizontal bool) (float64, bool) {
	switch token {
	case "left":
		return 0, horizontal
	case "right":
		return 1, horizontal
	case "top":
		return 0, !horizontal
	case "bottom":
		return 1, !horizontal
	case "center":
		return 0.5, true
	}
	if !strings.HasSuffix(token, "%") {
		return 0, false
	}
	number, err := strconv.ParseFloat(strings.TrimSuffix(token, "%"), 64)
	if err != nil {
		return 0, false
	}
	return number / 100, true
}
