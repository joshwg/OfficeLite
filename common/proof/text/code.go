package text

import (
	"regexp"
	"strings"
)

// CodeLine reports whether a paragraph reads as a line of program code
// rather than prose, so that a spelling checker leaves its identifiers
// alone:
//   - an assignment not ended by a full stop (vdd = 1.8;),
//   - a keyword that goes on as code (for ibias = ib, if (x) {, return x;,
//     def f(x):, for x in xs:),
//   - a line ending in ; { or } with code in it: an =, a call such as
//     surf(x, y), or an operator first (+ a.b + c;).
//
// A comment marker before code (% // #) is skipped. A list item that
// merely ends in a semicolon is prose, and so are "for me:" and "while
// (as it happened) we waited".
func CodeLine(s string) bool {
	t := strings.TrimSpace(strings.ReplaceAll(s, "\uFFFC", " "))
	for _, c := range []string{"//", "%", "#"} {
		if rest, ok := strings.CutPrefix(t, c); ok && rest != "" && !strings.HasPrefix(rest, " ") || ok && codeBody(strings.TrimSpace(rest)) {
			t = strings.TrimSpace(rest)
			break
		}
	}
	return codeBody(t)
}

var (
	codeAssign  = regexp.MustCompile(`^[A-Za-z_][\w.\[\]]*\s*[-+*/.^]?=\s*[^=\s]`)
	codeKeyword = regexp.MustCompile(`^(for|if|elif|elseif|else|while|until|function|def|return|switch|case|try|catch|import|from|var|let|const|class|struct|module|end)\b`)
	codeCall    = regexp.MustCompile(`[A-Za-z_]\w*\(`)
)

func codeBody(t string) bool {
	if t == "" {
		return false
	}
	switch {
	case codeAssign.MatchString(t):
		return !strings.HasSuffix(t, ".") // Total = sum of parts. is a sentence
	case codeKeyword.MatchString(t):
		kw := codeKeyword.FindString(t)
		rest := strings.TrimSpace(t[len(kw):])
		switch {
		case strings.ContainsAny(rest, "={"), strings.HasSuffix(rest, ";"),
			strings.HasPrefix(rest, "(") && strings.ContainsAny(rest[len(rest)-1:], "){"):
			return true // for i = 1:n, if (n > 0) {, return x;, while (busy)
		case strings.HasSuffix(rest, ":"): // Python, but not "for me:"
			return strings.ContainsAny(rest, "<>!(") || kw == "for" && strings.Contains(rest, " in ") ||
				kw == "def" || kw == "class" || kw == "else" || kw == "elif" || kw == "try"
		}
		return false
	}
	last := t[len(t)-1]
	if last != ';' && last != '{' && last != '}' {
		return false
	}
	return strings.Contains(t, "=") || codeCall.MatchString(t) || strings.ContainsAny(t[:1], "+-*/&|")
}
