package cli

import (
	"io"
	"os"
	"runtime"
	"sort"
	"strings"
)

type styler struct {
	enabled bool
}

func (a *app) outStyle() styler {
	return newStyler(a.out, a.noColor)
}

func (a *app) errStyle() styler {
	return newStyler(a.err, a.noColor)
}

func newStyler(w io.Writer, forceOff bool) styler {
	if forceOff {
		return styler{enabled: false}
	}
	return styler{enabled: supportsColor(w)}
}

func supportsColor(w io.Writer) bool {
	if os.Getenv("NO_COLOR") != "" || os.Getenv("SCLI_NO_COLOR") != "" {
		return false
	}
	if strings.EqualFold(os.Getenv("TERM"), "dumb") {
		return false
	}
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	if runtime.GOOS == "windows" {
		if fc := strings.TrimSpace(os.Getenv("FORCE_COLOR")); fc != "" {
			if fc == "0" || strings.EqualFold(fc, "false") {
				return false
			}
			return true
		}
		return os.Getenv("WT_SESSION") != "" ||
			os.Getenv("TERM_PROGRAM") != "" ||
			os.Getenv("TERM") != "" ||
			strings.EqualFold(os.Getenv("ConEmuANSI"), "ON") ||
			os.Getenv("ANSICON") != ""
	}
	return true
}

func (s styler) wrap(code, text string) string {
	if !s.enabled || text == "" {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

func (s styler) bold(text string) string   { return s.wrap("1", text) }
func (s styler) dim(text string) string    { return s.wrap("2", text) }
func (s styler) red(text string) string    { return s.wrap("31", text) }
func (s styler) green(text string) string  { return s.wrap("32", text) }
func (s styler) yellow(text string) string { return s.wrap("33", text) }
func (s styler) cyan(text string) string   { return s.wrap("36", text) }

func maxKeyLen(keys []string) int {
	width := 0
	for _, k := range keys {
		if n := len([]rune(k)); n > width {
			width = n
		}
	}
	return width
}

func levenshteinRunes(ra, rb []rune, maxDist int) int {
	if len(ra) == 0 {
		return len(rb)
	}
	if len(rb) == 0 {
		return len(ra)
	}
	diff := len(ra) - len(rb)
	if diff < 0 {
		diff = -diff
	}
	if maxDist >= 0 && diff > maxDist {
		return maxDist + 1
	}
	// Keep DP row sized to the shorter slice.
	if len(rb) > len(ra) {
		ra, rb = rb, ra
	}
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := 0; j <= len(rb); j++ {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		rowMin := cur[0]
		for j := 1; j <= len(rb); j++ {
			cost := 0
			if ra[i-1] != rb[j-1] {
				cost = 1
			}
			ins := cur[j-1] + 1
			del := prev[j] + 1
			sub := prev[j-1] + cost
			m := ins
			if del < m {
				m = del
			}
			if sub < m {
				m = sub
			}
			cur[j] = m
			if m < rowMin {
				rowMin = m
			}
		}
		if maxDist >= 0 && rowMin > maxDist {
			return maxDist + 1
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}

type scoredCandidate struct {
	name string
	dist int
}

func suggestSimilar(target string, candidates []string, maxResults int) []string {
	if target == "" || len(candidates) == 0 || maxResults <= 0 {
		return nil
	}
	targetRunes := []rune(strings.ToLower(target))
	threshold := 2
	targetLen := len(targetRunes)
	if targetLen <= 2 {
		threshold = 1
	} else if targetLen >= 6 {
		threshold = 3
	}
	seen := map[string]bool{}
	var matches []scoredCandidate
	for _, c := range candidates {
		if c == target || seen[c] {
			continue
		}
		seen[c] = true
		d := levenshteinRunes(targetRunes, []rune(strings.ToLower(c)), threshold)
		if d <= threshold {
			matches = append(matches, scoredCandidate{name: c, dist: d})
		}
	}
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].dist != matches[j].dist {
			return matches[i].dist < matches[j].dist
		}
		return matches[i].name < matches[j].name
	})
	if len(matches) > maxResults {
		matches = matches[:maxResults]
	}
	result := make([]string, len(matches))
	for i, m := range matches {
		result[i] = m.name
	}
	return result
}

func sanitizeTerminalText(s string) string {
	return sanitizeLogCommand(s)
}

func formatSuggestions(suggestions []string) string {
	if len(suggestions) == 0 {
		return ""
	}
	quoted := make([]string, len(suggestions))
	for i, s := range suggestions {
		quoted[i] = `"` + sanitizeTerminalText(s) + `"`
	}
	return "Có phải ý bạn: " + strings.Join(quoted, ", ") + "?"
}

func sortedKeys(items map[string]string) []string {
	keys := make([]string, 0, len(items))
	for key := range items {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func sortedBoolKeys(items map[string]bool) []string {
	keys := make([]string, 0, len(items))
	for key, v := range items {
		if v {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys
}
