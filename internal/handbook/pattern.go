package handbook

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"regexp/syntax"
	"slices"
	"strings"
)

// Pattern is a regular expression plus pieces of plain text. Every match must
// contain at least one of them. Looking for the text first is much faster than running the
// expression on every line of a large log or project.
type Pattern struct {
	re       *regexp.Regexp
	literals [][]byte
}

// String returns the regular expression as it is written in the handbook.
func (p Pattern) String() string { return p.re.String() }

// Patterns finds a line that matches at least one of its patterns.
type Patterns []Pattern

// Find returns where the first match starts in the line, or -1.
func (ps Patterns) Find(line []byte) int {
	for _, p := range ps {
		for _, lit := range p.literals {
			if !bytes.Contains(line, lit) {
				continue
			}
			if loc := p.re.FindIndex(line); loc != nil {
				return loc[0]
			}
			break
		}
	}
	return -1
}

// newPatterns compiles the "match" values of a file. Each must contain at least
// minLiteral characters of plain text, which keeps it specific.
func newPatterns(exprs []string, minLiteral int) (Patterns, error) {
	if len(exprs) == 0 {
		return nil, errors.New("match is missing")
	}
	var ps Patterns
	for _, expr := range exprs {
		re, err := regexp.Compile(expr)
		if err != nil {
			return nil, fmt.Errorf("match '%s' is not a valid regular expression: %w", expr, err)
		}
		tree, err := syntax.Parse(expr, syntax.Perl)
		if err != nil {
			return nil, err
		}
		if hasCaseInsensitiveFlag(expr) {
			return nil, fmt.Errorf("match '%s' uses (?i) for case-insensitive matching, which is not allowed; write the exact case instead", expr)
		}
		tree = tree.Simplify()
		p := Pattern{re: re}
		for _, lit := range requiredLiterals(tree) {
			p.literals = append(p.literals, []byte(lit))
			if len(lit) < minLiteral {
				p.literals = nil
				break
			}
		}
		if p.literals == nil {
			return nil, fmt.Errorf("match '%s' is too general: include at least %d characters in a row of the "+
				"exact text (if it contains |, in each alternative)", expr, minLiteral)
		}
		ps = append(ps, p)
	}
	return ps, nil
}

func hasCaseInsensitiveFlag(expr string) bool {
	escaped, inClass := false, false
	for i := 0; i < len(expr); i++ {
		if escaped {
			escaped = false
			continue
		}
		if expr[i] == '\\' {
			escaped = true
			continue
		}
		if expr[i] == '[' {
			inClass = true
			continue
		}
		if expr[i] == ']' {
			inClass = false
			continue
		}
		if !inClass && strings.HasPrefix(expr[i:], "(?i)") {
			return true
		}
	}
	return false
}

// requiredLiterals returns pieces of plain text, one of which must appear in
// every match of the expression, or nil if it can't tell.
func requiredLiterals(re *syntax.Regexp) []string {
	switch re.Op {
	case syntax.OpLiteral:
		if re.Flags&syntax.FoldCase != 0 {
			return nil // (?i): the text can appear in any case
		}
		return []string{string(re.Rune)}
	case syntax.OpCapture, syntax.OpPlus:
		return requiredLiterals(re.Sub[0])
	case syntax.OpAlternate:
		var all []string
		for _, sub := range re.Sub {
			lits := requiredLiterals(sub)
			if lits == nil {
				return nil
			}
			all = append(all, lits...)
		}
		return all
	case syntax.OpConcat:
		var best []string
		for _, sub := range re.Sub {
			if lits := requiredLiterals(sub); shortest(lits) > shortest(best) {
				best = lits
			}
		}
		return best
	}
	return nil
}

// shortest returns the length of the shortest text, or 0 if there is none.
func shortest(list []string) int {
	if len(list) == 0 {
		return 0
	}
	return len(slices.MinFunc(list, func(a, b string) int { return len(a) - len(b) }))
}
