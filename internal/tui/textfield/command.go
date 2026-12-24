package textfield

import (
	"slices"
	"strings"
	"unicode"
)

// command is a command of normal or visual mode.
type command struct {
	// count is the count typed, that of an operator and its motion
	// multiplied; 0 when none was.
	count int
	// op is the operator, d, c or y, or 0.
	op rune
	// name is the motion or the command itself. After an operator it may be
	// the operator again, for whole lines. i and a after an operator or in
	// visual mode name a text object, and gg is g.
	name rune
	// arg is the character f, t, r and their like take, or which text object.
	arg rune
}

func (c command) times() int { return max(1, c.count) }

// types reports whether c only goes into insert mode, where a count is for
// what is typed.
func (c command) types() bool { return c.op == 0 && strings.ContainsRune("iaIAoO", c.name) }

// changes reports whether c, in visual mode, may change the text.
func (c command) changes() bool { return strings.ContainsRune("dcxDCr~JpP", c.name) && c.op == 0 }

// parsed is what [parse] makes of the keys typed.
type parsed int

const (
	bad   parsed = iota // no command starts so
	more                // it takes more keys
	whole               // it is one
)

// maxCount caps counts, so that typing many digits can't overflow.
const maxCount = 99999

const (
	motions   = "hjklwbe0^$G;,"
	finds     = "fFtT"
	operators = "dcy"
	objects   = "w\"'`()b{}B[]<>"
)

// parse reads keys as a command of normal mode, or of visual mode.
func parse(keys []rune, visual bool) (command, parsed) {
	var c command
	count := func() {
		n := 0
		for len(keys) > 0 && (keys[0] >= '1' && keys[0] <= '9' || keys[0] == '0' && n > 0) {
			n = min(n*10+int(keys[0]-'0'), maxCount)
			keys = keys[1:]
		}
		if n > 0 {
			c.count = min(c.times()*n, maxCount)
		}
	}
	count()
	if len(keys) == 0 {
		return c, more
	}
	if !visual && strings.ContainsRune(operators, keys[0]) {
		c.op, keys = keys[0], keys[1:]
		count()
		if len(keys) == 0 {
			return c, more
		}
		if keys[0] == c.op {
			c.name = c.op
			return c, whole
		}
	}
	c.name, keys = keys[0], keys[1:]
	// arg reads the character that ends the command, one of those in set
	// unless it is empty.
	arg := func(set string) (command, parsed) {
		if len(keys) == 0 {
			return c, more
		}
		if set != "" && !strings.ContainsRune(set, keys[0]) {
			return c, bad
		}
		c.arg = keys[0]
		return c, whole
	}
	if c.name == keyHome {
		c.name = '0'
		return c, whole
	}
	switch {
	case strings.ContainsRune(motions, c.name):
		return c, whole
	case strings.ContainsRune(finds, c.name):
		return arg("")
	case c.name == 'g':
		return arg("g")
	case (visual || c.op != 0) && (c.name == 'i' || c.name == 'a'):
		return arg(objects)
	case c.op != 0:
		return c, bad
	case c.name == 'r':
		return arg("")
	case visual && strings.ContainsRune("dcyxDC~JpPvV", c.name):
		return c, whole
	case visual:
		return c, bad
	}
	switch c.name {
	case 'x':
		c.op, c.name = 'd', 'l'
	case 'D':
		c.op, c.name = 'd', '$'
	case 'C':
		c.op, c.name = 'c', '$'
	case 'i', 'a', 'I', 'A', 'o', 'O', '~', 'J', 'p', 'P', 'u', '.', 'v', 'V', keyRedo:
	default:
		return c, bad
	}
	return c, whole
}

// takesCharacter reports whether the command keys begins goes on with any
// character: f, t, r and their like.
func takesCharacter(keys []rune, visual bool) bool {
	c, state := parse(keys, visual)
	return state == more && (strings.ContainsRune(finds, c.name) || c.name == 'r') && c.name != 0
}

// reach is where a motion goes, and what an operator covers with it.
type reach struct {
	to int
	// inclusive is set when the character at to is covered too, and lines
	// when whole lines are.
	inclusive, lines bool
}

// motion is where c, a motion, goes from the cursor. ok is false when it
// can't go anywhere.
func (b *buffer) motion(c command) (r reach, ok bool) {
	start, end, n := b.lineStart(b.pos), b.lineEnd(b.pos), c.times()
	switch c.name {
	case 'h':
		return reach{to: max(start, b.pos-n)}, b.pos > start
	case 'l':
		last := end
		if c.op == 0 && b.vim.mode == Normal {
			last = max(start, end-1)
		}
		return reach{to: min(last, b.pos+n)}, b.pos < last
	case 'j', 'k':
		return b.rows(c)
	case 'w':
		if c.op == 'c' && b.pos < end && class(b.text[b.pos]) != blank {
			// cw leaves the space after the word, as ce does, and stays in
			// a word of one character.
			p := b.pos
			for p+1 < len(b.text) && class(b.text[p+1]) == class(b.text[p]) {
				p++
			}
			for ; n > 1 && p < b.lastChar(); n-- {
				p = b.nextEnd(p)
			}
			return reach{to: p, inclusive: true}, true
		}
		p := b.pos
		for i := range n {
			from := p
			if p = b.nextWord(p); p == from {
				break
			}
			if i == n-1 && c.op != 0 {
				// The last word of a line ends where the line does, and an
				// empty line is a word with its line break.
				p = min(p, max(b.lineEnd(from), from+1))
			}
		}
		if c.op == 0 {
			p = min(p, b.lastChar())
		}
		return reach{to: p}, p > b.pos
	case 'b':
		p := b.pos
		for ; n > 0 && p > 0; n-- {
			p = b.prevWord(p)
		}
		return reach{to: p}, p < b.pos
	case 'e':
		p := b.pos
		for ; n > 0 && p < b.lastChar(); n-- {
			p = b.nextEnd(p)
		}
		return reach{to: p, inclusive: true}, p > b.pos || c.op != 0 && b.pos < len(b.text)
	case '0':
		return reach{to: start}, true
	case '^':
		return reach{to: b.firstNonBlank(b.pos)}, true
	case '$':
		p := b.pos
		if n > 1 {
			if p = b.downLines(p, n-1); p == b.lineStart(b.pos) {
				return reach{}, false
			}
		}
		p = b.lineEnd(p) // in visual mode with the line break
		return reach{to: p}, c.op == 0 || p > b.pos
	case 'g', 'G':
		p := 0
		switch {
		case c.count > 0:
			p = b.downLines(0, c.count-1)
		case c.name == 'G':
			p = b.lineStart(len(b.text))
		}
		return reach{to: b.firstNonBlank(p), lines: true}, true
	case 'f', 'F', 't', 'T':
		b.vim.memory.find = command{name: c.name, arg: c.arg}
		return b.find(c.name, c.arg, n, false)
	case ';', ',':
		f := b.vim.memory.find
		if f.name == 0 {
			return reach{}, false
		}
		if c.name == ',' {
			f.name ^= 'f' ^ 'F' // t and T differ by the same
		}
		return b.find(f.name, f.arg, n, true)
	}
	return reach{}, false
}

// rows is the motion j or k: over rows of the wrapped text, or for an operator
// over lines. There are none to go to in a single line.
func (b *buffer) rows(c command) (reach, bool) {
	n := c.times()
	if !b.lines {
		return reach{}, false
	}
	if c.op == 0 {
		v := &b.vim
		if v.want == 0 {
			v.want = b.column() + 1
		}
		if c.name == 'k' {
			n = -n
		}
		to := b.vertical(n, v.want-1)
		return reach{to: to}, to != b.pos
	}
	from := b.lineStart(b.pos)
	to := from
	if c.name == 'j' {
		to = b.downLines(from, n)
	} else {
		for range n {
			if to > 0 {
				to = b.lineStart(to - 1)
			}
		}
	}
	return reach{to: to, lines: true}, to != from
}

// find is where the character ch is that f, F, t or T, name, goes to the nth
// of, in the cursor's line. again is set for ; and , which go past a character
// that t or T stopped beside.
func (b *buffer) find(name, ch rune, n int, again bool) (reach, bool) {
	start, end := b.lineStart(b.pos), b.lineEnd(b.pos)
	step, beside := 1, name == 't' || name == 'T'
	if name == 'F' || name == 'T' {
		step = -1
	}
	p := b.pos + step
	if beside && again && n == 1 && p >= start && p < end && b.text[p] == ch {
		p += step
	}
	for ; p >= start && p < end; p += step {
		if b.text[p] != ch {
			continue
		}
		if n--; n == 0 {
			if beside {
				p -= step
			}
			return reach{to: p, inclusive: step > 0}, true
		}
	}
	return reach{}, false
}

// downLines is where the line n below that of p starts, or the last line.
func (b *buffer) downLines(p, n int) int {
	p = b.lineStart(p)
	for range n {
		e := b.lineEnd(p)
		if e == len(b.text) {
			break
		}
		p = e + 1
	}
	return p
}

// firstNonBlank is the first character that isn't a space in the line of p, or
// the line's last when all are.
func (b *buffer) firstNonBlank(p int) int {
	start, end := b.lineStart(p), b.lineEnd(p)
	for p = start; p < end; p++ {
		if !unicode.IsSpace(b.text[p]) {
			return p
		}
	}
	return max(start, end-1)
}

// lastChar is where the cursor is on the text's last character.
func (b *buffer) lastChar() int {
	return max(b.lineStart(len(b.text)), len(b.text)-1)
}

// The classes of characters words are made of.
const (
	blank = iota
	punctuation
	letters
)

func class(r rune) int {
	switch {
	case unicode.IsSpace(r):
		return blank
	case r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r):
		return letters
	}
	return punctuation
}

// wordEnd is just after the word at p, or p when it is on none.
func (b *buffer) wordEnd(p int) int {
	if p >= len(b.text) || class(b.text[p]) == blank {
		return p
	}
	from := class(b.text[p])
	for p < len(b.text) && class(b.text[p]) == from {
		p++
	}
	return p
}

// emptyLine reports whether p is on a line with nothing in it, which counts as
// a word.
func (b *buffer) emptyLine(p int) bool { return b.lineStart(p) == b.lineEnd(p) }

// nextWord is where the word after p starts, or the end of the text.
func (b *buffer) nextWord(p int) int {
	from := p
	for p = b.wordEnd(p); p < len(b.text) && class(b.text[p]) == blank; p++ {
		if p > from && b.emptyLine(p) {
			break
		}
	}
	return p
}

// prevWord is where the word before p starts, or the start of the text.
func (b *buffer) prevWord(p int) int {
	for p--; p > 0 && class(b.text[p]) == blank; p-- {
		if b.emptyLine(p) {
			return p
		}
	}
	if p <= 0 {
		return 0
	}
	for p > 0 && class(b.text[p-1]) == class(b.text[p]) {
		p--
	}
	return p
}

// nextEnd is the last character of the word that ends next after p, or of the
// text.
func (b *buffer) nextEnd(p int) int {
	for p++; p < len(b.text) && class(b.text[p]) == blank; p++ {
	}
	return min(max(p, b.wordEnd(p)-1), b.lastChar())
}

// object is the text that c, a text object, names around p: text[from:to].
// lines is set when it is whole lines.
func (b *buffer) object(c command, p int) (from, to int, lines, ok bool) {
	around := c.name == 'a'
	switch c.arg {
	case 'w':
		from, to, ok = b.word(p, c.times(), around)
		return from, to, false, ok
	case '"', '\'', '`':
		from, to, ok = b.quoted(p, c.arg, around)
		return from, to, false, ok
	case '(', ')', 'b':
		return b.bracketed(p, '(', ')', c.times(), around)
	case '{', '}', 'B':
		return b.bracketed(p, '{', '}', c.times(), around)
	case '[', ']':
		return b.bracketed(p, '[', ']', c.times(), around)
	}
	return b.bracketed(p, '<', '>', c.times(), around)
}

// word is the object iw or aw at p, as Vim finds it: n words and the spaces
// between them, each counted by iw, and for aw with the space after the last,
// or else before the first. It may go over line breaks, and an empty line
// counts as a space. ok is false when the text has fewer.
func (b *buffer) word(p, n int, around bool) (from, to int, ok bool) {
	start := b.lineStart(p)
	for from = p; from > start && b.classAt(from-1) == b.classAt(p); {
		from--
	}
	spaced := b.classAt(from) == blank
	last, inclusive := from, true
	for i := range n {
		if i > 0 {
			// From the last character onto the next, past a line's end.
			if last >= len(b.text) {
				return 0, 0, false
			}
			if last++; last > b.lineStart(last) && last == b.lineEnd(last) {
				if last == len(b.text) {
					return 0, 0, false
				}
				last++
			}
			inclusive = true
		}
		if (b.classAt(last) == blank) == around {
			if last, ok = b.spacedEnd(last); !ok {
				return 0, 0, false
			}
			continue
		}
		switch next := b.areaEnd(last); {
		case next > b.lineStart(next):
			last = next - 1
		case next > last && next > 0:
			last = next - 1
			if last > b.lineStart(last) {
				last--
			}
		default:
			last, inclusive = next, false
		}
	}
	if around && !spaced && b.classAt(last) != blank {
		before := from
		for before > start && class(b.text[before-1]) == blank {
			before--
		}
		if before > start { // or it is how far the line is indented
			from = before
		}
	}
	to = last
	if inclusive && last < b.lineEnd(last) {
		to++ // but of an empty line it covers nothing
	}
	return from, to, true
}

// classAt is the class of the character at p, a space where there is none.
func (b *buffer) classAt(p int) int {
	if p >= len(b.text) {
		return blank
	}
	return class(b.text[p])
}

// areaEnd is just after the word or the spaces at p, with the spaces after a
// word, but no further than the line's end, or the start of the next from there.
func (b *buffer) areaEnd(p int) int {
	end := b.lineEnd(p)
	if p == end {
		return min(p+1, len(b.text))
	}
	k := b.classAt(p)
	for p < end && b.classAt(p) == k {
		p++
	}
	for k != blank && p < end && b.classAt(p) == blank {
		p++
	}
	return p
}

// spacedEnd is the last character of the word after the spaces at p, or of
// the word at p, or an empty line on the way. ok is false when there is none.
func (b *buffer) spacedEnd(p int) (last int, ok bool) {
	for first := p; b.classAt(p) == blank; p++ {
		if p > first && b.emptyLine(p) {
			return p, true
		}
		if p >= len(b.text) {
			return 0, false
		}
	}
	return b.wordEnd(p) - 1, true
}

// quoted is what is between two quotes q in the line of p: those p is in, or
// the next. For around they are in it, with the space after them, or else
// before.
func (b *buffer) quoted(p int, q rune, around bool) (from, to int, ok bool) {
	start, end := b.lineStart(p), b.lineEnd(p)
	first := -1
	for i := start; i < end; i++ {
		switch {
		case b.text[i] == '\\':
			i++
		case b.text[i] != q:
		case first < 0:
			first = i
		case i < p:
			first = -1
		default:
			if !around {
				return first + 1, i, true
			}
			from, to = first, i+1
			for to < end && class(b.text[to]) == blank {
				to++
			}
			if to == i+1 {
				for from > start && class(b.text[from-1]) == blank {
					from--
				}
			}
			return from, to, true
		}
	}
	return 0, 0, false
}

// bracketed is what is between the brackets around p, the nth pair counting
// outwards, or else between the next ones. For around they are in it. Between brackets that have lines to
// themselves it is those lines.
func (b *buffer) bracketed(p int, open, shut rune, n int, around bool) (from, to int, lines, ok bool) {
	if len(b.text) == 0 {
		return 0, 0, false, false
	}
	p = min(p, len(b.text)-1)
	depth := 0
	if b.text[p] == shut {
		p--
	}
	for from = p; from >= 0; from-- {
		if b.text[from] == shut {
			depth++
		} else if b.text[from] == open {
			if depth > 0 {
				depth--
			} else if n--; n == 0 {
				break
			}
		}
	}
	if from < 0 {
		next := slices.Index(b.text[max(p, 0):], open)
		if next < 0 {
			return 0, 0, false, false
		}
		from = max(p, 0) + next
	}
	depth = 0
	for to = from + 1; to < len(b.text); to++ {
		if b.text[to] == open {
			depth++
		} else if b.text[to] == shut {
			if depth == 0 {
				break
			}
			depth--
		}
	}
	if to == len(b.text) {
		return 0, 0, false, false
	}
	if around {
		return from, to + 1, false, true
	}
	from++
	if from == to-1 && b.text[from] == '\n' {
		return from, from, false, true
	}
	if start := b.lineStart(to); from < start-1 && b.text[from] == '\n' && b.onlyBlanks(start, to) {
		return from + 1, start - 1, true, true
	}
	return from, to, false, true
}

func (b *buffer) onlyBlanks(from, to int) bool {
	return !slices.ContainsFunc(b.text[from:to], func(r rune) bool { return !unicode.IsSpace(r) })
}

// normal carries out c, a command of normal mode.
func (b *buffer) normal(c command) {
	if c.op != 0 {
		b.operate(c)
		return
	}
	v := &b.vim
	switch c.name {
	case 'i', 'a', 'I', 'A':
		switch c.name {
		case 'a':
			b.pos = min(b.pos+1, b.lineEnd(b.pos))
		case 'I':
			p := b.firstNonBlank(b.pos)
			if b.pos = p; p < b.lineEnd(p) && class(b.text[p]) == blank {
				b.pos = p + 1 // nothing but spaces: after them
			}
		case 'A':
			b.pos = b.lineEnd(b.pos)
		}
		v.mode = Insert
	case 'o', 'O':
		if b.lines {
			b.openLine(c.name)
			v.mode = Insert
		}
	case 'v', 'V':
		v.anchor, v.mode = b.pos, Visual
		if c.name == 'V' {
			v.mode = VisualLine
		}
	case 'r':
		if to := b.pos + c.times(); to <= b.lineEnd(b.pos) {
			b.overwrite(b.pos, to, c.arg)
		}
	case '~':
		to := min(b.pos+c.times(), b.lineEnd(b.pos))
		b.swapCase(b.pos, to)
		b.pos = to
	case 'J':
		b.join(max(1, c.count-1))
	case 'p', 'P':
		b.put(c.name == 'p', c.times())
	case 'j', 'k':
		if !b.lines { // there is no line to go to here, but there may be a field
			v.memory.moved = c.times()
			if c.name == 'k' {
				v.memory.moved = -c.times()
			}
			return
		}
		fallthrough
	default:
		if r, ok := b.motion(c); ok {
			b.pos = r.to
		}
	}
}

// openLine starts a new line below the cursor's, or above it for O.
func (b *buffer) openLine(name rune) {
	if name == 'O' {
		p := b.lineStart(b.pos)
		b.replace(p, p, []rune{'\n'})
		b.pos = p
		return
	}
	p := b.lineEnd(b.pos)
	b.replace(p, p, []rune{'\n'})
}

// overwrite puts ch in place of each character of text[from:to] but line
// breaks, leaving the cursor on the last. A line break takes the place of all
// of them.
func (b *buffer) overwrite(from, to int, ch rune) {
	if ch == '\n' {
		b.replace(from, to, []rune{'\n'})
		return
	}
	with := slices.Clone(b.text[from:to])
	for i, r := range with {
		if r != '\n' {
			with[i] = ch
		}
	}
	b.replace(from, to, with)
	b.pos = max(from, b.pos-1)
}

// swapCase makes the capitals of text[from:to] small and the others capitals.
func (b *buffer) swapCase(from, to int) {
	with := slices.Clone(b.text[from:to])
	for i, r := range with {
		if unicode.IsUpper(r) {
			with[i] = unicode.ToLower(r)
		} else {
			with[i] = unicode.ToUpper(r)
		}
	}
	b.replace(from, to, with)
}

// join joins the next n lines to the cursor's, with a space in place of each
// line break and the spaces after it, where there is something to keep apart.
func (b *buffer) join(n int) {
	for range n {
		at := b.lineEnd(b.pos)
		if at == len(b.text) {
			return
		}
		to := at + 1
		for to < len(b.text) && b.text[to] != '\n' && unicode.IsSpace(b.text[to]) {
			to++
		}
		var with []rune
		empty := at == b.lineStart(at) || to == len(b.text) || b.text[to] == '\n'
		if !empty && !unicode.IsSpace(b.text[at-1]) && b.text[to] != ')' {
			with = []rune{' '}
		}
		b.replace(at, to, with)
		b.pos = at
	}
}

// put puts what was last yanked or deleted n times: after the cursor, or
// before it, or for whole lines below its line or above. In a single line,
// lines go in as text does.
func (b *buffer) put(after bool, n int) {
	m := b.vim.memory
	if !m.filled {
		return
	}
	n = max(1, min(n, maxGrowth/(len(m.yanked)+1)))
	if m.lines && b.lines {
		block := slices.Repeat(append(slices.Clone(m.yanked), '\n'), n)
		at := b.lineStart(b.pos)
		if after {
			if at = b.lineEnd(b.pos); at == len(b.text) {
				b.replace(at, at, slices.Concat([]rune{'\n'}, block[:len(block)-1]))
				b.pos = b.firstNonBlank(at + 1)
				return
			}
			at++
		}
		b.replace(at, at, block)
		b.pos = b.firstNonBlank(at)
		return
	}
	at := b.pos
	if after {
		at = min(at+1, b.lineEnd(at))
	}
	with := slices.Repeat(b.clean(string(m.yanked)), n)
	b.replace(at, at, with)
	if slices.Contains(with, '\n') {
		b.pos = at
	} else if len(with) > 0 {
		b.pos--
	}
}

// operate carries out c, an operator with a motion or text object.
func (b *buffer) operate(c command) {
	from, to, lines := b.pos, b.pos, false
	at := b.pos // where y leaves the cursor
	switch c.name {
	case c.op:
		if to, lines = b.downLines(b.pos, c.times()-1), true; c.times() > 1 && to == b.lineStart(b.pos) {
			return // there is no line below
		}
	case 'i', 'a':
		var ok bool
		if from, to, lines, ok = b.object(c, b.pos); !ok {
			return
		}
		at = from
	default:
		r, ok := b.motion(c)
		if !ok && c.op == 'c' && strings.ContainsRune("hlwe$", c.name) && (c.name != '$' || c.times() == 1) {
			r = reach{to: b.pos} // nothing to delete, but text to type
		} else if !ok {
			return
		}
		from, to, lines = min(b.pos, r.to), max(b.pos, r.to), r.lines
		at = from
		if c.name == 'k' {
			at = min(from+b.pos-b.lineStart(b.pos), b.lineEnd(from))
		}
		if r.inclusive {
			to = min(to+1, len(b.text))
		}
		if (c.name == 'w' || c.name == 'b') && to == b.lineStart(to) && from < to {
			// Going over words to the start of a line covers nothing of that
			// line, nor the line break before it, and is of whole lines when
			// it goes from the start of one.
			to--
			lines = b.onlyBlanks(b.lineStart(from), from)
		}
	}
	if c.op == 'y' {
		b.yank(from, to, lines)
		b.pos = at
		return
	}
	if c.op == 'd' && !lines && b.breaks(from, to) > 0 && b.onlyBlanks(b.lineStart(from), from) && b.onlyBlanks(to, b.lineEnd(to)) {
		lines = true // nothing but spaces would be left of them
	}
	b.cut(c.op, from, to, lines)
}

// wholeLines is the lines that text[from:to] is on, without the last's line
// break.
func (b *buffer) wholeLines(from, to int) (int, int) {
	return b.lineStart(from), b.lineEnd(to)
}

// yank remembers text[from:to], or its lines, and copies it.
func (b *buffer) yank(from, to int, lines bool) {
	b.keep(from, to, lines)
	s := string(b.vim.memory.yanked)
	b.vim.memory.copied = &s
}

// keep remembers text[from:to], or its lines, for putting.
func (b *buffer) keep(from, to int, lines bool) {
	if lines {
		from, to = b.wholeLines(from, to)
	}
	m := b.vim.memory
	m.yanked, m.lines, m.filled = slices.Clone(b.text[from:to]), lines, true
}

// cut deletes text[from:to], or its lines, remembering it. For the operator c
// it goes into insert mode there, on an empty line in place of lines.
func (b *buffer) cut(op rune, from, to int, lines bool) {
	if lines {
		from, to = b.wholeLines(from, to)
	}
	if len(b.text) > 0 && (lines || to > from) {
		b.keep(from, to, lines)
	}
	if op == 'c' {
		b.replace(from, to, nil)
		b.vim.mode = Insert
		return
	}
	if !lines {
		b.replace(from, to, nil)
		return
	}
	switch {
	case to < len(b.text):
		to++
	case from > 0:
		from--
	}
	b.replace(from, to, nil)
	b.pos = b.firstNonBlank(from)
}

// selection is the text selected, text[from:to], or nothing.
func (b *buffer) selection() (from, to int) {
	v := b.vim
	if v.mode != Visual && v.mode != VisualLine {
		return 0, 0
	}
	from, to = min(v.anchor, b.pos), max(v.anchor, b.pos)
	if v.mode == VisualLine {
		from, to = b.lineStart(from), b.lineEnd(to)
	}
	return from, min(to+1, len(b.text))
}

// spanOf is the size of the selection.
func (b *buffer) spanOf() span {
	v := &b.vim
	from, last := min(v.anchor, b.pos), max(v.anchor, b.pos)
	return span{
		breaks: b.breaks(from, last),
		tail:   last - max(from, b.lineStart(last)) + 1,
		whole:  v.mode == VisualLine,
	}
}

// breaks is how many line breaks text[from:to] has.
func (b *buffer) breaks(from, to int) int {
	return strings.Count(string(b.text[from:to]), "\n")
}

// selectSpan selects as much as s from the cursor on.
func (b *buffer) selectSpan(s span) {
	v := &b.vim
	v.anchor, v.mode = b.pos, Visual
	if s.whole {
		v.mode = VisualLine
	}
	p := b.pos
	if s.breaks > 0 {
		p = b.downLines(p, s.breaks)
	}
	b.pos = max(p, min(p+s.tail-1, b.lineEnd(p)-1))
}

// visual carries out c, a command of visual mode.
func (b *buffer) visual(c command) {
	v := &b.vim
	from, to := b.selection()
	last, lines := max(v.anchor, b.pos), v.mode == VisualLine
	if lines {
		to = b.lineEnd(last) // without the line break
	}
	switch c.name {
	case 'i', 'a':
		b.selectObject(c)
		return
	case 'v', 'V':
		to := Visual
		if c.name == 'V' {
			to = VisualLine
		}
		if v.mode == to {
			to = Normal
		}
		v.mode = to
		return
	case 'd', 'x', 'c', 'D', 'C', 'y', 'r', '~', 'J', 'p', 'P':
		v.mode = Normal
	default:
		if r, ok := b.motion(c); ok {
			b.pos = r.to
		}
		return
	}
	switch c.name {
	case 'd', 'x':
		b.cut('d', from, to, lines)
	case 'c':
		b.cut('c', from, to, lines)
	case 'D':
		b.cut('d', from, last, true)
	case 'C':
		b.cut('c', from, last, true)
	case 'y':
		at := from
		b.yank(from, to, lines)
		b.pos = at
	case 'r':
		b.overwrite(from, to, c.arg)
		b.pos = from
	case '~':
		b.swapCase(from, to)
		b.pos = from
	case 'J':
		n := b.breaks(from, last)
		b.pos = from
		b.join(max(1, n))
	case 'p', 'P':
		b.putOver(from, to, lines, c.times(), c.name == 'p')
	}
}

// putOver puts what was last yanked or deleted n times in place of
// text[from:to], whole lines if lines is set, and remembers what was there
// instead if swap is.
func (b *buffer) putOver(from, to int, lines bool, n int, swap bool) {
	m := b.vim.memory
	if !m.filled {
		return
	}
	n = max(1, min(n, maxGrowth/(len(m.yanked)+1)))
	block := b.lines && (lines || m.lines) // on lines of its own
	var with []rune
	if block {
		with = slices.Repeat(append([]rune{'\n'}, m.yanked...), n)
		if lines {
			with = with[1:]
		} else {
			with = append(with, '\n')
		}
	} else {
		with = slices.Repeat(b.clean(string(m.yanked)), n)
	}
	if swap {
		b.keep(from, to, lines)
	}
	b.replace(from, to, with)
	switch {
	case block && lines:
		b.pos = b.firstNonBlank(from)
	case block:
		b.pos = b.firstNonBlank(from + 1)
	case slices.Contains(with, '\n'):
		b.pos = from
	default:
		b.pos = max(from, b.pos-1)
	}
}

// selectObject selects the text object c names. iw and aw add to a selection
// of more than one character.
func (b *buffer) selectObject(c command) {
	v := &b.vim
	p, grow := b.pos, c.arg == 'w' && b.pos != v.anchor
	if grow && b.pos > v.anchor {
		p = min(p+1, len(b.text))
	} else if grow {
		p = max(0, p-1)
	}
	from, to, lines, ok := b.object(c, p)
	if !ok || from >= to {
		return
	}
	switch {
	case grow && b.pos > v.anchor:
		b.pos = to - 1
	case grow:
		b.pos = from
	default:
		v.anchor, b.pos = from, to-1
		if lines {
			b.pos = to // the last line break too
		}
	}
	v.mode = Visual
}
