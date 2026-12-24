package internal

import (
	"html"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var (
	htmlHidden = regexp.MustCompile(`(?is)<style\b.*?</style>|<script\b.*?</script>|<!--.*?-->`)
	htmlBreak  = regexp.MustCompile(`(?i)<br\s*/?>|</(p|div|li|tr|h[1-6])>`)
	htmlCell   = regexp.MustCompile(`(?i)</t[dh]>`)
	htmlTag    = regexp.MustCompile(`(?s)</?[a-zA-Z][^>]*>`)
)

// htmlText reduces an HTML fragment to plain text, one block per line.
func htmlText(s string) string {
	s = htmlHidden.ReplaceAllString(s, "")
	s = strings.NewReplacer("\r", " ", "\n", " ").Replace(s) // source line breaks aren't visible
	s = htmlBreak.ReplaceAllString(s, "\n")
	s = htmlCell.ReplaceAllString(s, " ")
	s = htmlTag.ReplaceAllString(s, "")
	var lines []string
	for _, line := range strings.Split(html.UnescapeString(s), "\n") {
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

func cleanText(s string) string { return strings.TrimSpace(html.UnescapeString(s)) }

func atoi(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}

func roundCents(f float64) float64 {
	return math.Round(f*100) / 100
}
