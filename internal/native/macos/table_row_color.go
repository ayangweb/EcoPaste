//go:build darwin

package macos

import (
	"math"
	"strconv"
	"strings"
)

// rowColor is one parsed CSS color. Components use the 0...1 range NSColor
// expects, so the parser stays independent from AppKit and remains testable
// without a main-thread drawing context.
type rowColor struct {
	Red, Green, Blue, Alpha float64
}

// parseRowColor parses the solid CSS colors the clipboard classifier accepts.
// Gradients are parsed by parseRowGradient instead; the newer color spaces
// (lab, oklch, color-mix and friends) have no compact AppKit equivalent and
// fall back to the row's type label without a swatch.
func parseRowColor(value string) (rowColor, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return rowColor{}, false
	}
	lower := strings.ToLower(value)
	switch {
	case strings.HasPrefix(lower, "#"):
		return parseHexRowColor(value)
	case strings.HasPrefix(lower, "rgb("), strings.HasPrefix(lower, "rgba("):
		return parseRGBRowColor(value)
	case strings.HasPrefix(lower, "hsl("), strings.HasPrefix(lower, "hsla("):
		return parseHSLRowColor(value)
	case strings.HasPrefix(lower, "hwb("):
		return parseHWBRowColor(value)
	default:
		return rowColor{}, false
	}
}

func parseHexRowColor(value string) (rowColor, bool) {
	digits := value[1:]
	channels := make([]uint8, 0, 4)
	switch len(digits) {
	case 3, 4:
		for _, digit := range digits {
			channel, ok := parseHexChannel(string(digit))
			if !ok {
				return rowColor{}, false
			}
			channels = append(channels, channel*0x11)
		}
	case 6, 8:
		for index := 0; index < len(digits); index += 2 {
			channel, ok := parseHexChannel(digits[index : index+2])
			if !ok {
				return rowColor{}, false
			}
			channels = append(channels, channel)
		}
	default:
		return rowColor{}, false
	}
	alpha := uint8(0xff)
	if len(channels) == 4 {
		alpha = channels[3]
	}
	return rowColor{
		Red:   float64(channels[0]) / 0xff,
		Green: float64(channels[1]) / 0xff,
		Blue:  float64(channels[2]) / 0xff,
		Alpha: float64(alpha) / 0xff,
	}, true
}

func parseHexChannel(value string) (uint8, bool) {
	channel, err := strconv.ParseUint(value, 16, 8)
	if err != nil {
		return 0, false
	}
	return uint8(channel), true
}

// colorFunctionArgs splits the body of a CSS color function. Both the
// comma-separated legacy syntax and the space-separated syntax are accepted;
// a slash separates alpha in the latter.
func colorFunctionArgs(body string) (args []string, alpha string, ok bool) {
	body = strings.TrimSpace(body)
	if slash := strings.Index(body, "/"); slash >= 0 {
		alpha = strings.TrimSpace(body[slash+1:])
		body = strings.TrimSpace(body[:slash])
		if alpha == "" {
			return nil, "", false
		}
	}
	if strings.Contains(body, ",") {
		for _, part := range strings.Split(body, ",") {
			if part = strings.TrimSpace(part); part != "" {
				args = append(args, part)
			}
		}
	} else {
		args = strings.Fields(body)
	}
	if len(args) == 0 {
		return nil, "", false
	}
	// rgba(255, 0, 0, 0.5) carries alpha as the fourth legacy argument.
	if alpha == "" && len(args) == 4 {
		alpha = args[3]
		args = args[:3]
	}
	return args, alpha, true
}

func colorFunctionBody(value string, names ...string) (string, bool) {
	value = strings.TrimSpace(value)
	lower := strings.ToLower(value)
	for _, name := range names {
		if strings.HasPrefix(lower, name+"(") && strings.HasSuffix(lower, ")") {
			return strings.TrimSpace(value[len(name)+1 : len(value)-1]), true
		}
	}
	return "", false
}

func parseRGBRowColor(value string) (rowColor, bool) {
	body, ok := colorFunctionBody(value, "rgb", "rgba")
	if !ok {
		return rowColor{}, false
	}
	args, alphaText, ok := colorFunctionArgs(body)
	if !ok || len(args) != 3 {
		return rowColor{}, false
	}
	components := make([]float64, 3)
	for index, part := range args {
		component, ok := parseRGBComponent(part)
		if !ok {
			return rowColor{}, false
		}
		components[index] = component
	}
	alpha := 1.0
	if alphaText != "" {
		if alpha, ok = parseAlphaComponent(alphaText); !ok {
			return rowColor{}, false
		}
	}
	return rowColor{
		Red:   components[0],
		Green: components[1],
		Blue:  components[2],
		Alpha: alpha,
	}, true
}

func parseRGBComponent(value string) (float64, bool) {
	value = strings.TrimSpace(value)
	if strings.HasSuffix(value, "%") {
		percent, ok := parseFloat(strings.TrimSuffix(value, "%"))
		if !ok {
			return 0, false
		}
		return clamp01(percent / 100), true
	}
	number, ok := parseFloat(value)
	if !ok {
		return 0, false
	}
	return clamp01(number / 255), true
}

func parseAlphaComponent(value string) (float64, bool) {
	value = strings.TrimSpace(value)
	if strings.HasSuffix(value, "%") {
		percent, ok := parseFloat(strings.TrimSuffix(value, "%"))
		if !ok {
			return 0, false
		}
		return clamp01(percent / 100), true
	}
	number, ok := parseFloat(value)
	if !ok {
		return 0, false
	}
	return clamp01(number), true
}

func parseHSLRowColor(value string) (rowColor, bool) {
	body, ok := colorFunctionBody(value, "hsl", "hsla")
	if !ok {
		return rowColor{}, false
	}
	args, alphaText, ok := colorFunctionArgs(body)
	if !ok || len(args) != 3 {
		return rowColor{}, false
	}
	hue, ok := parseHue(args[0])
	if !ok {
		return rowColor{}, false
	}
	saturation, ok := parsePercentage(args[1])
	if !ok {
		return rowColor{}, false
	}
	lightness, ok := parsePercentage(args[2])
	if !ok {
		return rowColor{}, false
	}
	alpha := 1.0
	if alphaText != "" {
		if alpha, ok = parseAlphaComponent(alphaText); !ok {
			return rowColor{}, false
		}
	}
	red, green, blue := hslToRGB(hue, saturation, lightness)
	return rowColor{Red: red, Green: green, Blue: blue, Alpha: alpha}, true
}

func parseHWBRowColor(value string) (rowColor, bool) {
	body, ok := colorFunctionBody(value, "hwb")
	if !ok {
		return rowColor{}, false
	}
	args, alphaText, ok := colorFunctionArgs(body)
	if !ok || len(args) != 3 {
		return rowColor{}, false
	}
	hue, ok := parseHue(args[0])
	if !ok {
		return rowColor{}, false
	}
	whiteness, ok := parsePercentage(args[1])
	if !ok {
		return rowColor{}, false
	}
	blackness, ok := parsePercentage(args[2])
	if !ok {
		return rowColor{}, false
	}
	alpha := 1.0
	if alphaText != "" {
		if alpha, ok = parseAlphaComponent(alphaText); !ok {
			return rowColor{}, false
		}
	}
	red, green, blue := hwbToRGB(hue, whiteness, blackness)
	return rowColor{Red: red, Green: green, Blue: blue, Alpha: alpha}, true
}

func parseHue(value string) (float64, bool) {
	value = strings.ToLower(strings.TrimSpace(value))
	multiplier := 1.0
	switch {
	case strings.HasSuffix(value, "grad"):
		value = strings.TrimSuffix(value, "grad")
		multiplier = 360.0 / 400.0
	case strings.HasSuffix(value, "deg"):
		value = strings.TrimSuffix(value, "deg")
	case strings.HasSuffix(value, "turn"):
		value = strings.TrimSuffix(value, "turn")
		multiplier = 360.0
	case strings.HasSuffix(value, "rad"):
		value = strings.TrimSuffix(value, "rad")
		multiplier = 180.0 / math.Pi
	}
	number, ok := parseFloat(value)
	if !ok {
		return 0, false
	}
	degrees := math.Mod(number*multiplier, 360)
	if degrees < 0 {
		degrees += 360
	}
	return degrees, true
}

func parsePercentage(value string) (float64, bool) {
	value = strings.TrimSpace(value)
	value = strings.TrimSuffix(value, "%")
	number, ok := parseFloat(value)
	if !ok {
		return 0, false
	}
	return clamp01(number / 100), true
}

func parseFloat(value string) (float64, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}
	number, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
		return 0, false
	}
	return number, true
}

func clamp01(value float64) float64 {
	if value < 0 {
		return 0
	}
	if value > 1 {
		return 1
	}
	return value
}

func hslToRGB(hue, saturation, lightness float64) (float64, float64, float64) {
	hue /= 360
	if saturation == 0 {
		return lightness, lightness, lightness
	}
	second := lightness * (1 + saturation)
	if lightness >= 0.5 {
		second = lightness + saturation - lightness*saturation
	}
	first := 2*lightness - second
	return hueChannel(first, second, hue+1.0/3.0),
		hueChannel(first, second, hue),
		hueChannel(first, second, hue-1.0/3.0)
}

// hwbToRGB mixes whiteness and blackness over the fully saturated hue. Once
// they cover the full range the hue disappears and only their ratio remains.
func hwbToRGB(hue, whiteness, blackness float64) (float64, float64, float64) {
	red, green, blue := hslToRGB(hue, 1, 0.5)
	if total := whiteness + blackness; total >= 1 {
		gray := whiteness / total
		return gray, gray, gray
	}
	scale := 1 - whiteness - blackness
	return red*scale + whiteness, green*scale + whiteness, blue*scale + whiteness
}

func hueChannel(first, second, hue float64) float64 {
	if hue < 0 {
		hue++
	}
	if hue > 1 {
		hue--
	}
	switch {
	case hue < 1.0/6.0:
		return first + (second-first)*6*hue
	case hue < 0.5:
		return second
	case hue < 2.0/3.0:
		return first + (second-first)*(2.0/3.0-hue)*6
	default:
		return first
	}
}
