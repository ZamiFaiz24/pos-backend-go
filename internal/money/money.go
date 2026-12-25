package money

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Up to 8 digits before the dot and up to 2 after: 99999999.99 is the maximum.
var decimalPattern = regexp.MustCompile(`^\d{1,8}(\.\d{1,2})?$`)

// ParseCents converts "18000.5" into 1800050 cents.
func ParseCents(s string) (int64, error) {
	if !decimalPattern.MatchString(s) {
		return 0, fmt.Errorf("invalid price format: %q", s)
	}

	parts := strings.SplitN(s, ".", 2)
	whole, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, err
	}

	var fraction int64
	if len(parts) == 2 {
		f := parts[1]
		if len(f) == 1 {
			f += "0"
		}
		fraction, err = strconv.ParseInt(f, 10, 64)
		if err != nil {
			return 0, err
		}
	}

	return whole*100 + fraction, nil
}

// FormatCents converts 1800050 cents into "18000.50".
func FormatCents(cents int64) string {
	return fmt.Sprintf("%d.%02d", cents/100, cents%100)
}