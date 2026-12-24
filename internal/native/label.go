package native

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// TrayLabel is the label beside the menu bar's icon: a dot of the status's
// color unless online, then the unread count. The color is an ANSI escape
// (24-bit foreground), which ParseTrayLabel reads.
func TrayLabel(count string, status Status) string {
	rgb, ok := statusColor(status)
	if !ok {
		return count
	}
	label := fmt.Sprintf("\033[38;2;%d;%d;%dm●\033[0m", rgb[0], rgb[1], rgb[2])
	if count != "" {
		label += " " + count
	}
	return label
}

// ParseTrayLabel splits a label into its colored parts, for Wails'
// application.SystemTrayLabelParser (whose default drops the colors): it
// reads 24-bit foregrounds (38;2;r;g;b) and resets (0); other escapes are
// dropped.
func ParseTrayLabel(label string) ([]application.SystemTrayLabelPart, error) {
	var parts []application.SystemTrayLabelPart
	var text strings.Builder
	fg := ""
	flush := func() {
		if text.Len() > 0 {
			parts = append(parts, application.SystemTrayLabelPart{Text: text.String(), FgColor: fg})
			text.Reset()
		}
	}
	for rest := label; rest != ""; {
		start := strings.Index(rest, "\033[")
		if start < 0 {
			text.WriteString(rest)
			break
		}
		text.WriteString(rest[:start])
		end := strings.IndexByte(rest[start:], 'm')
		if end < 0 {
			text.WriteString(rest[start:])
			break
		}
		code := rest[start+2 : start+end]
		rest = rest[start+end+1:]
		flush()
		fg = colorOf(code, fg)
	}
	flush()
	return parts, nil
}

// colorOf is the foreground after an escape's code: a 24-bit color in
// hex, none after a reset, unchanged otherwise.
func colorOf(code, current string) string {
	if code == "0" || code == "" {
		return ""
	}
	f := strings.Split(code, ";")
	if len(f) != 5 || f[0] != "38" || f[1] != "2" {
		return current
	}
	var rgb [3]uint64
	for i, v := range f[2:] {
		n, err := strconv.ParseUint(v, 10, 8)
		if err != nil {
			return current
		}
		rgb[i] = n
	}
	return fmt.Sprintf("#%02X%02X%02X", rgb[0], rgb[1], rgb[2])
}

// statusColor is the color of a status's dot, as web shows it (amber-500,
// red-500); online has none: the menu bar shows no dot then.
func statusColor(s Status) ([3]uint8, bool) {
	switch s {
	case StatusAway:
		return [3]uint8{0xF5, 0x9E, 0x0B}, true
	case StatusDND:
		return [3]uint8{0xEF, 0x44, 0x44}, true
	case StatusOnline:
		return [3]uint8{}, false
	default:
		return [3]uint8{}, false
	}
}
