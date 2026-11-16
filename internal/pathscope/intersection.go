package pathscope

import (
	"fmt"
	"regexp"
	"regexp/syntax"
	"slices"
	"strings"
	"unicode"

	globsyn "github.com/gobwas/glob/syntax"
	"github.com/gobwas/glob/syntax/ast"
)

// globIntersection decides whether the languages of two valid globs intersect.
// The product of their regular-expression programs is finite, even for **.
func globIntersection(a, b string) bool {
	pa, err := globProgram(a)
	if err != nil {
		return false
	}
	pb, err := globProgram(b)
	if err != nil {
		return false
	}
	type pair struct{ a, b uint32 }
	queue := []pair{{uint32(pa.Start), uint32(pb.Start)}}
	seen := map[pair]bool{}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		if seen[p] {
			continue
		}
		seen[p] = true
		x, y := &pa.Inst[p.a], &pb.Inst[p.b]
		if x.Op == syntax.InstMatch && y.Op == syntax.InstMatch {
			return true
		}
		for _, n := range epsilon(x) {
			queue = append(queue, pair{n, p.b})
		}
		for _, n := range epsilon(y) {
			queue = append(queue, pair{p.a, n})
		}
		if runeInstruction(x) && runeInstruction(y) && runeOverlap(x, y) {
			queue = append(queue, pair{x.Out, y.Out})
		}
	}
	return false
}

func epsilon(i *syntax.Inst) []uint32 {
	switch i.Op {
	case syntax.InstAlt, syntax.InstAltMatch:
		return []uint32{i.Out, i.Arg}
	case syntax.InstNop, syntax.InstCapture:
		return []uint32{i.Out}
	}
	return nil
}

func runeInstruction(i *syntax.Inst) bool {
	switch i.Op {
	case syntax.InstRune, syntax.InstRune1, syntax.InstRuneAny, syntax.InstRuneAnyNotNL:
		return true
	}
	return false
}

func runeOverlap(a, b *syntax.Inst) bool {
	boundaries := []rune{0, unicode.MaxRune + 1, '\n', '\n' + 1}
	for _, inst := range []*syntax.Inst{a, b} {
		if len(inst.Rune) == 1 {
			boundaries = append(boundaries, inst.Rune[0], inst.Rune[0]+1)
		} else {
			for i := 0; i+1 < len(inst.Rune); i += 2 {
				boundaries = append(boundaries, inst.Rune[i], inst.Rune[i+1]+1)
			}
		}
	}
	slices.Sort(boundaries)
	for _, r := range boundaries {
		if r <= unicode.MaxRune && instructionMatches(a, r) && instructionMatches(b, r) {
			return true
		}
	}
	return false
}

func instructionMatches(i *syntax.Inst, r rune) bool {
	switch i.Op {
	case syntax.InstRuneAny:
		return true
	case syntax.InstRuneAnyNotNL:
		return r != '\n'
	default:
		return i.MatchRune(r)
	}
}

func globProgram(pattern string) (*syntax.Prog, error) {
	tree, err := globsyn.Parse(pattern)
	if err != nil {
		return nil, err
	}
	expr := globExpression(tree)
	re, err := syntax.Parse(expr, syntax.Perl)
	if err != nil {
		return nil, err
	}
	return syntax.Compile(re.Simplify())
}

func globExpression(n *ast.Node) string {
	switch n.Kind {
	case ast.KindPattern:
		var out strings.Builder
		for i := 0; i < len(n.Children); i++ {
			child := n.Children[i]
			// Like Match, **/ may consume zero directories.
			if child.Kind == ast.KindSuper && i+1 < len(n.Children) && n.Children[i+1].Kind == ast.KindText {
				text := n.Children[i+1].Value.(ast.Text).Text
				if strings.HasPrefix(text, "/") {
					out.WriteString("(?s:.*/)?")
					out.WriteString(regexp.QuoteMeta(text[1:]))
					i++
					continue
				}
			}
			out.WriteString(globExpression(child))
		}
		return out.String()
	case ast.KindAnyOf:
		parts := make([]string, 0, len(n.Children))
		for _, child := range n.Children {
			parts = append(parts, globExpression(child))
		}
		return "(?:" + strings.Join(parts, "|") + ")"
	case ast.KindText:
		return regexp.QuoteMeta(n.Value.(ast.Text).Text)
	case ast.KindAny:
		return "[^/]*"
	case ast.KindSuper:
		return "(?s:.*)"
	case ast.KindSingle:
		return "[^/]"
	case ast.KindList:
		v := n.Value.(ast.List)
		chars := ""
		for _, r := range v.Chars {
			chars += fmt.Sprintf("\\x{%x}", r)
		}
		if v.Not {
			chars = "^" + chars
		}
		return "[" + chars + "]"
	case ast.KindRange:
		v := n.Value.(ast.Range)
		prefix := ""
		if v.Not {
			prefix = "^"
		}
		return fmt.Sprintf("[%s\\x{%x}-\\x{%x}]", prefix, v.Lo, v.Hi)
	}
	return ""
}
