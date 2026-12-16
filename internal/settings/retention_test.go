package settings

import (
	"errors"
	"testing"
)

func TestRetentionFormatAndParseRoundTrip(t *testing.T) {
	cases := map[Retention]string{
		{Unit: RetentionForever}:          "forever",
		{Value: 0, Unit: RetentionDays}:   "forever",
		{Value: 2, Unit: RetentionHours}:  "2h",
		{Value: 3, Unit: RetentionDays}:   "3d",
		{Value: 2, Unit: RetentionWeeks}:  "2w",
		{Value: 1, Unit: RetentionMonths}: "1mo",
		{Value: 365, Unit: RetentionDays}: "365d",
	}
	for retention, want := range cases {
		if got := FormatRetention(retention); got != want {
			t.Errorf("FormatRetention(%+v) = %q, want %q", retention, got, want)
		}
		decoded, err := ParseRetention(want)
		if err != nil {
			t.Fatalf("ParseRetention(%q): %v", want, err)
		}
		if decoded != retention && !(want == "forever" && decoded == (Retention{Unit: RetentionForever})) {
			t.Errorf("ParseRetention(%q) = %+v, want %+v", want, decoded, retention)
		}
	}
}

func TestParseRetentionRejectsInvalidValues(t *testing.T) {
	for _, text := range []string{"", "d", "7", "xd", "1mox"} {
		if _, err := ParseRetention(text); !errors.Is(err, ErrInvalidRetention) {
			t.Errorf("ParseRetention(%q) error = %v, want ErrInvalidRetention", text, err)
		}
	}
	if _, err := ParseRetention("2y"); !errors.Is(err, ErrInvalidRetentionUnit) {
		t.Errorf("ParseRetention(2y) error = %v, want ErrInvalidRetentionUnit", err)
	}
}
