// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"strings"
	"sync"
)

// ExpressionID is one licence or exception id read from an SPDX
// expression.
type ExpressionID struct {
	// ID is the id as SPDX spells it. Known ids carry SPDX's spelling no
	// matter how they were written; unknown ids keep their own spelling.
	ID string
	// Known is true when the id is in lc's table of SPDX ids.
	Known bool
}

// Expression is one SPDX-License-Identifier expression.
type Expression struct {
	// Text is the expression, normalised: ids in SPDX's spelling,
	// operators in capitals, single spaces, and only the brackets needed
	// to keep the meaning (plus tightest, then WITH, then AND, then OR).
	// When Malformed is true, Text is the original with white space
	// collapsed instead.
	Text string
	// Licenses holds the licence ids, once each, in order of appearance.
	Licenses []ExpressionID
	// Exceptions holds the exception ids from WITH clauses, once each, in
	// order of appearance.
	Exceptions []ExpressionID
	// Malformed is true when the expression could not be parsed, or was
	// too long or too deeply bracketed. The ids that could be read are
	// still listed; in a malformed expression only known ids are listed,
	// the other words are probably prose.
	Malformed bool
}

// Limits on what one SPDX line may hold. Beyond either limit the result
// is malformed; the parser never panics and never recurses without a
// limit.
const (
	// spdxMaxLineBytes is the most of a line the parser looks at.
	spdxMaxLineBytes = 1000
	// spdxMaxDepth is the deepest bracket nesting accepted.
	spdxMaxDepth = 50
)

// spdxExceptionIds are the SPDX exception ids lc knows. This is a short
// hand-picked list; plan 4.1 refreshes the licence data, and this list
// with it.
var spdxExceptionIds = []string{
	"Autoconf-exception-2.0",
	"Autoconf-exception-3.0",
	"Bison-exception-2.2",
	"Classpath-exception-2.0",
	"GCC-exception-3.1",
	"LLVM-exception",
	"Linux-syscall-note",
	"OCCT-exception-1.0",
	"OpenJDK-assembly-exception-1.0",
	"Qt-GPL-exception-1.0",
	"WxWindows-exception-3.1",
}

// The lookup maps are built once from the slices above.
var (
	spdxLicenseIdMap   = sync.OnceValue(func() map[string]string { return buildSpdxIdMap(spdxLicenseIds) })
	spdxExceptionIdMap = sync.OnceValue(func() map[string]string { return buildSpdxIdMap(spdxExceptionIds) })
)

func buildSpdxIdMap(ids []string) map[string]string {
	m := make(map[string]string, len(ids))
	for _, id := range ids {
		m[strings.ToLower(id)] = id
	}
	return m
}

// isKnownSpdxLicenseRef reports whether id is an SPDX reference id,
// which is known whatever it points at: LicenseRef-x or
// DocumentRef-x:LicenseRef-y. The comparison ignores case.
func isKnownSpdxLicenseRef(id string) bool {
	lower := strings.ToLower(id)
	if strings.HasPrefix(lower, "licenseref-") {
		return true
	}
	return strings.HasPrefix(lower, "documentref-") && strings.Contains(lower, "licenseref-")
}

// spdxTokenKind is the kind of one token of an SPDX expression.
type spdxTokenKind int

const (
	spdxTokenID spdxTokenKind = iota
	spdxTokenAnd
	spdxTokenOr
	spdxTokenWith
	spdxTokenLeftParen
	spdxTokenRightParen
)

// spdxToken is one token. text holds the id (or operator) as written;
// plus is true when the token ended in "+"; raw is the text exactly as
// written, including any "+", used to report unknown ids as-is.
type spdxToken struct {
	kind spdxTokenKind
	text string
	plus bool
	raw  string
}

// spdxTokenByte reports whether c can be part of a token. Brackets are
// tokens of their own and so are not part of one.
func spdxTokenByte(c byte) bool {
	switch {
	case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		return true
	}
	return strings.IndexByte("-.+:", c) >= 0
}

// spdxIdOrBracketByte reports whether c may appear in a well-formed
// expression: an id character, a bracket or white space. Anything else
// is foreign, and an expression holding a foreign character is
// malformed.
func spdxIdOrBracketByte(c byte) bool {
	switch c {
	case '(', ')', ' ', '\t', '\n', '\r', '\v', '\f':
		return true
	}
	return spdxTokenByte(c)
}

// spdxHasForeignChars reports whether text holds any character that
// cannot be in an SPDX expression: not an id character, a bracket or
// white space. Such text is a stray "%s", "$LICENSE" or a URL, and the
// characters the tokenizer would have dropped silently made it look
// like a well-formed expression.
func spdxHasForeignChars(text string) bool {
	for i := 0; i < len(text); i++ {
		if !spdxIdOrBracketByte(text[i]) {
			return true
		}
	}
	return false
}

// spdxTokenize splits text into tokens. Anything that cannot be part of
// a token (white space and anything else) separates tokens and is
// skipped; use spdxHasForeignChars to tell that apart from an
// expression that holds none of these characters at all. It cannot
// fail: whatever it is given, it returns tokens or nothing.
func spdxTokenize(text string) []spdxToken {
	var tokens []spdxToken
	for i := 0; i < len(text); {
		switch text[i] {
		case '(':
			tokens = append(tokens, spdxToken{kind: spdxTokenLeftParen, text: "("})
			i++
			continue
		case ')':
			tokens = append(tokens, spdxToken{kind: spdxTokenRightParen, text: ")"})
			i++
			continue
		}
		if !spdxTokenByte(text[i]) {
			i++
			continue
		}
		start := i
		for i < len(text) && spdxTokenByte(text[i]) {
			i++
		}
		run := text[start:i]
		tok := spdxToken{kind: spdxTokenID, text: run, raw: run}
		switch strings.ToUpper(run) {
		case "AND":
			tok.kind = spdxTokenAnd
		case "OR":
			tok.kind = spdxTokenOr
		case "WITH":
			tok.kind = spdxTokenWith
		default:
			// Full stops end sentences rather than ids: "MIT." and
			// "Apache-2.0." are MIT and Apache-2.0. No SPDX id ends in
			// a full stop, so dropping every trailing one loses nothing,
			// and dropping all of them keeps "0.." as stable as "0.".
			for len(run) > 1 && strings.HasSuffix(run, ".") {
				run = run[:len(run)-1]
			}
			tok.text = run
			tok.raw = run
			// An id may end in "+" for "or any later version". Split it
			// off only when the rest holds no other "+", so "A+B" stays
			// one unknown id.
			if len(run) > 1 && run[len(run)-1] == '+' && strings.LastIndexByte(run[:len(run)-1], '+') < 0 {
				tok.text = run[:len(run)-1]
				tok.plus = true
			}
		}
		tokens = append(tokens, tok)
	}
	return tokens
}

// collapseSpdxWhitespace joins runs of white space into single spaces
// and trims the ends.
func collapseSpdxWhitespace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// spdxNode is one node of a parsed expression.
type spdxNodeKind int

const (
	spdxNodeAtom spdxNodeKind = iota
	spdxNodeWith
	spdxNodeAnd
	spdxNodeOr
)

type spdxNode struct {
	kind spdxNodeKind
	// id is the licence of an atom or of a WITH clause's licence.
	id ExpressionID
	// text is how an atom is written out, the id plus any "+".
	text string
	// exc is the exception of a WITH clause.
	exc ExpressionID
	// ops holds the operands of an AND or OR node.
	ops []*spdxNode
}

// render writes the node back out in normalised form. The only brackets
// ever added are around an OR that is an operand of AND: AND is tighter
// than OR, so without them the meaning would change. Brackets around an
// AND inside an OR, or around anything at the top, fall away. The tree
// is at most spdxMaxDepth deep, so this recursion is bounded.
func (n *spdxNode) render() string {
	switch n.kind {
	case spdxNodeAtom:
		return n.text
	case spdxNodeWith:
		return n.id.ID + " WITH " + n.exc.ID
	default:
		sep := " AND "
		if n.kind == spdxNodeOr {
			sep = " OR "
		}
		parts := make([]string, 0, len(n.ops))
		for _, op := range n.ops {
			s := op.render()
			if n.kind == spdxNodeAnd && op.kind == spdxNodeOr {
				s = "(" + s + ")"
			}
			parts = append(parts, s)
		}
		return strings.Join(parts, sep)
	}
}

// spdxParser parses tokens into nodes. It never panics and stops at the
// first error, setting malformed.
type spdxParser struct {
	tokens    []spdxToken
	pos       int
	malformed bool
}

func (p *spdxParser) peek() (spdxToken, bool) {
	if p.pos < len(p.tokens) {
		return p.tokens[p.pos], true
	}
	return spdxToken{}, false
}

// parseSpdxExpression parses the text of one SPDX-License-Identifier
// line, after comment endings have been stripped. It always returns a
// result: a well-formed Expression, or a malformed one holding the ids
// that could be read. When there is nothing to read at all, Text is
// empty.
func parseSpdxExpression(text string) Expression {
	// The limit applies to the collapsed text, so that parsing a
	// malformed result again gives the same result however the white
	// space happened to be arranged.
	full := collapseSpdxWhitespace(text)
	parsed := full
	if len(parsed) > spdxMaxLineBytes {
		parsed = parsed[:spdxMaxLineBytes]
	}

	// A character that cannot be in an expression at all marks the whole
	// expression malformed, even when what is left tokenises into a
	// tidy looking id.
	bad := spdxHasForeignChars(parsed)

	tokens := spdxTokenize(parsed)
	if len(tokens) == 0 && !bad {
		return Expression{}
	}

	// The old space-separated style, "mit unlicense gpl-2.0": ids with no
	// operators at all. List every known id and flag it malformed.
	if !spdxHasOperators(tokens) {
		ids := 0
		for _, tok := range tokens {
			if tok.kind == spdxTokenID {
				ids++
			}
		}
		if ids > 1 {
			expr := Expression{Text: full, Malformed: true}
			expr.Licenses = spdxKnownIdsFromTokens(tokens)
			return expr
		}
	}

	p := &spdxParser{tokens: tokens}
	node := p.parseExpression(0)
	if p.malformed || node == nil || p.pos != len(p.tokens) || bad {
		expr := Expression{Text: full, Malformed: true}
		expr.Licenses = spdxKnownIdsFromTokens(tokens)
		return expr
	}

	expr := Expression{Text: node.render()}
	for _, id := range spdxNodeIDs(node) {
		switch id.Kind {
		case "exception":
			if !spdxContainsID(expr.Exceptions, id.ID) {
				expr.Exceptions = append(expr.Exceptions, id.ID)
			}
		default:
			if !spdxContainsID(expr.Licenses, id.ID) {
				expr.Licenses = append(expr.Licenses, id.ID)
			}
		}
	}
	return expr
}

// spdxHasOperators reports whether any token is an operator or a
// bracket, as opposed to plain ids.
func spdxHasOperators(tokens []spdxToken) bool {
	for _, tok := range tokens {
		if tok.kind != spdxTokenID {
			return true
		}
	}
	return false
}

// spdxNodeID is a licence or exception id collected from a parsed tree.
type spdxNodeID struct {
	ID ExpressionID
	// Kind is "license" or "exception".
	Kind string
}

func spdxContainsID(list []ExpressionID, id ExpressionID) bool {
	for _, x := range list {
		if x.ID == id.ID {
			return true
		}
	}
	return false
}

// spdxNodeIDs walks the parsed tree and returns every licence and
// exception id in order of appearance. The tree is at most
// spdxMaxDepth deep, so this recursion is bounded.
func spdxNodeIDs(n *spdxNode) []spdxNodeID {
	switch n.kind {
	case spdxNodeAtom:
		return []spdxNodeID{{ID: n.id, Kind: "license"}}
	case spdxNodeWith:
		return []spdxNodeID{
			{ID: n.id, Kind: "license"},
			{ID: n.exc, Kind: "exception"},
		}
	default:
		var ids []spdxNodeID
		for _, op := range n.ops {
			ids = append(ids, spdxNodeIDs(op)...)
		}
		return ids
	}
}

// spdxKnownIdsFromTokens lists the known licence ids in tokens, once
// each, in order of appearance. Malformed expressions use it: words that
// are not known ids are probably prose and are not reported.
func spdxKnownIdsFromTokens(tokens []spdxToken) []ExpressionID {
	var out []ExpressionID
	for _, tok := range tokens {
		if tok.kind != spdxTokenID {
			continue
		}
		id := lookupSpdxLicense(tok)
		if !id.Known || spdxContainsID(out, id) {
			continue
		}
		out = append(out, id)
	}
	return out
}

// lookupSpdxLicense resolves a token against the licence table. Ids
// match in any case and come back in SPDX's spelling. "X+": if the
// table holds "X+" that is the id; otherwise the id is "X" and the
// caller keeps the "+" in the text. Unknown ids keep their own
// spelling, including any "+". LicenseRef-... ids are always known.
func lookupSpdxLicense(tok spdxToken) ExpressionID {
	m := spdxLicenseIdMap()
	if tok.plus {
		if id, ok := m[strings.ToLower(tok.text+"+")]; ok {
			return ExpressionID{ID: id, Known: true}
		}
	}
	if id, ok := m[strings.ToLower(tok.text)]; ok {
		return ExpressionID{ID: id, Known: true}
	}
	if isKnownSpdxLicenseRef(tok.text) {
		return ExpressionID{ID: tok.text, Known: true}
	}
	return ExpressionID{ID: tok.raw, Known: false}
}

// parseExpression parses a whole expression, OR being the loosest
// operator. depth counts brackets and stops the recursion at
// spdxMaxDepth.
func (p *spdxParser) parseExpression(depth int) *spdxNode {
	if depth > spdxMaxDepth {
		p.malformed = true
		return nil
	}
	return p.parseOr(depth)
}

func (p *spdxParser) parseOr(depth int) *spdxNode {
	first := p.parseAnd(depth)
	if first == nil {
		return nil
	}
	var ops []*spdxNode
	for {
		tok, ok := p.peek()
		if !ok || tok.kind != spdxTokenOr {
			break
		}
		p.pos++
		next := p.parseAnd(depth)
		if next == nil {
			return nil
		}
		ops = append(ops, next)
	}
	if len(ops) == 0 {
		return first
	}
	// Flatten "A OR B OR C" chains, brackets around them included, so
	// "(A OR B) OR C" normalises to "A OR B OR C".
	node := &spdxNode{kind: spdxNodeOr}
	spdxFlatten(node, first)
	for _, op := range ops {
		spdxFlatten(node, op)
	}
	return node
}

func (p *spdxParser) parseAnd(depth int) *spdxNode {
	first := p.parseWith(depth)
	if first == nil {
		return nil
	}
	var ops []*spdxNode
	for {
		tok, ok := p.peek()
		if !ok || tok.kind != spdxTokenAnd {
			break
		}
		p.pos++
		next := p.parseWith(depth)
		if next == nil {
			return nil
		}
		ops = append(ops, next)
	}
	if len(ops) == 0 {
		return first
	}
	node := &spdxNode{kind: spdxNodeAnd}
	spdxFlatten(node, first)
	for _, op := range ops {
		spdxFlatten(node, op)
	}
	return node
}

// spdxFlatten appends op to node, taking a same-kind group apart so
// "A AND B AND C" does not grow needless brackets.
func spdxFlatten(node *spdxNode, op *spdxNode) {
	if op.kind == node.kind {
		node.ops = append(node.ops, op.ops...)
		return
	}
	node.ops = append(node.ops, op)
}

// parseWith parses an atom and an optional WITH clause. WITH binds
// tighter than AND, so it only ever follows a bare id, never a bracketed
// group or another WITH clause.
func (p *spdxParser) parseWith(depth int) *spdxNode {
	node := p.parsePrimary(depth)
	if node == nil {
		return nil
	}
	tok, ok := p.peek()
	if !ok || tok.kind != spdxTokenWith || node.kind != spdxNodeAtom {
		return node
	}
	p.pos++
	excTok, ok := p.peek()
	if !ok || excTok.kind != spdxTokenID || excTok.plus {
		p.malformed = true
		return nil
	}
	p.pos++
	return &spdxNode{
		kind: spdxNodeWith,
		id:   node.id,
		exc:  lookupSpdxException(excTok),
	}
}

// lookupSpdxException resolves an exception id, matching in any case and
// reporting SPDX's spelling. Unknown exceptions keep their own spelling.
func lookupSpdxException(tok spdxToken) ExpressionID {
	if id, ok := spdxExceptionIdMap()[strings.ToLower(tok.text)]; ok {
		return ExpressionID{ID: id, Known: true}
	}
	return ExpressionID{ID: tok.text, Known: false}
}

// parsePrimary parses a bare id with an optional "+", or a bracketed
// expression.
func (p *spdxParser) parsePrimary(depth int) *spdxNode {
	tok, ok := p.peek()
	if !ok {
		p.malformed = true
		return nil
	}
	switch tok.kind {
	case spdxTokenLeftParen:
		p.pos++
		inner := p.parseExpression(depth + 1)
		if inner == nil {
			return nil
		}
		closing, ok := p.peek()
		if !ok || closing.kind != spdxTokenRightParen {
			p.malformed = true
			return nil
		}
		p.pos++
		return inner
	case spdxTokenID:
		p.pos++
		id := lookupSpdxLicense(tok)
		text := id.ID
		if tok.plus && id.Known && id.ID == tok.text {
			// The base id is known but the table holds no "X+" entry:
			// keep the "+" in the text. The table's "X+" entries and
			// unknown ids already carry their "+" in ID.
			text = id.ID + "+"
		}
		return &spdxNode{kind: spdxNodeAtom, id: id, text: text}
	default:
		p.malformed = true
		return nil
	}
}
