package mdterm

import "bytes"

// Incremental code highlighting (spec §12.7).
//
// Highlighting is gated on the fenced block's language word. Past that gate the
// scanner is deliberately language-agnostic: it recognises the shapes that all
// of the listed languages share and sorts them into five classes. It works one
// complete code line at a time and carries the state of an unterminated block
// comment or multiline string across lines, and therefore across input chunks.

// maxCodeLine bounds the held partial code line defensively (spec §18.2).
const maxCodeLine = 1 << 16

// hlClass is a token class.
type hlClass uint8

const (
	hlNormal hlClass = iota
	hlKeyword
	hlPunct
	hlString // string literals and regular expressions
	hlComment
)

// hlMode is the construct a line may open and a later line close.
type hlMode uint8

const (
	hlNone hlMode = iota
	hlInComment
	hlInString
)

type highlighter struct {
	on   bool   // the block's language is recognised
	mode hlMode // an unterminated construct carried over from an earlier line
	term string // what closes it
	buf  []byte // the code line under accumulation
}

// start arms the highlighter for a code block with the given language word.
func (h *highlighter) start(lang string) {
	*h = highlighter{on: highlightLangs[lowerASCII(lang)]}
}

// write consumes code text, which the parser delivers line by line but which a
// handler is not required to split that way.
func (h *highlighter) write(r *renderer, b []byte) error {
	for len(b) > 0 {
		i := bytes.IndexByte(b, '\n')
		if i < 0 {
			h.buf = append(h.buf, b...)
			if len(h.buf) >= maxCodeLine {
				return h.emitLine(r, false)
			}
			return nil
		}
		h.buf = append(h.buf, b[:i]...)
		if err := h.emitLine(r, true); err != nil {
			return err
		}
		b = b[i+1:]
	}
	return nil
}

// finish flushes the held line and its final token at block close (spec §12.7).
func (h *highlighter) finish(r *renderer) error {
	if len(h.buf) == 0 {
		return nil
	}
	return h.emitLine(r, false)
}

func (h *highlighter) emitLine(r *renderer, newline bool) error {
	if err := r.beginContent(); err != nil {
		return err
	}
	// A line starts with no style carried over from the previous one.
	r.codeBase = false
	err := h.tokenize(r, h.buf)
	h.buf = h.buf[:0]
	if err != nil {
		return err
	}
	if newline {
		if r.codeBase {
			// Close the base style before the line ending so it never spans one.
			if err := r.writeStyle(r.theme.CodeBlock.Off); err != nil {
				return err
			}
			r.codeBase = false
		}
		return r.writeString("\n")
	}
	if r.codeBase {
		r.codeBase = false
		return r.writeStyle(r.theme.CodeBlock.Off)
	}
	return nil
}

// tokenize splits one complete line into classified runs. Every byte of the
// line reaches exactly one run, so stripping the style sequences from the output
// recovers the source exactly (spec §12.7).
func (h *highlighter) tokenize(r *renderer, line []byte) error {
	i := 0
	for i < len(line) {
		if h.mode != hlNone {
			class := hlComment
			if h.mode == hlInString {
				class = hlString
			}
			j, done := scanPast(line, i, h.term)
			if done {
				h.mode, h.term = hlNone, ""
			}
			if err := r.codeToken(class, line[i:j]); err != nil {
				return err
			}
			i = j
			continue
		}

		start, class := i, hlNormal
		switch c := line[i]; {
		case c == ' ' || c == '\t':
			// Whitespace carries no token class of its own.
			for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
				i++
			}

		case startsLineComment(line, i):
			i, class = len(line), hlComment

		case c == '/' && i+1 < len(line) && line[i+1] == '*':
			i, class = h.open(line, i+2, "*/", hlInComment), hlComment

		case bytes.HasPrefix(line[i:], []byte("<!--")):
			i, class = h.open(line, i+4, "-->", hlInComment), hlComment

		case c == '"' || c == '\'':
			class = hlString
			if i+2 < len(line) && line[i+1] == c && line[i+2] == c {
				i = h.open(line, i+3, string(line[i:i+3]), hlInString)
			} else {
				i = scanQuoted(line, i)
			}

		case c == '`':
			i, class = h.open(line, i+1, "`", hlInString), hlString

		case isIdentByte(c) && !isASCIIDigit(c):
			for i < len(line) && isIdentByte(line[i]) {
				i++
			}
			if codeKeywords[string(line[start:i])] {
				class = hlKeyword
			}

		case isCodePunct(c):
			// Adjacent operators read as one token, so ":=" and "==" are not
			// broken into separately styled pieces.
			class = hlPunct
			for i++; i < len(line) && isCodePunct(line[i]); i++ {
				if startsLineComment(line, i) || startsBlockComment(line, i) {
					break
				}
			}

		default:
			// Anything else, including numbers and non-ASCII text, is ordinary
			// content; advance by one byte so the walk always progresses.
			for i < len(line) && !isCodeBoundary(line[i]) {
				i++
			}
			if i == start {
				i++
			}
		}
		if err := r.codeToken(class, line[start:i]); err != nil {
			return err
		}
	}
	return nil
}

// open records a construct that may run past the end of this line and returns
// where it ends on this one.
func (h *highlighter) open(line []byte, from int, term string, mode hlMode) int {
	end, done := scanPast(line, from, term)
	if !done {
		h.mode, h.term = mode, term
	}
	return end
}

// scanPast returns the offset just past the next occurrence of term, or the end
// of the line when it does not occur.
func scanPast(line []byte, from int, term string) (int, bool) {
	if from >= len(line) {
		return len(line), false
	}
	if i := bytes.Index(line[from:], []byte(term)); i >= 0 {
		return from + i + len(term), true
	}
	return len(line), false
}

// scanQuoted consumes a single-line string literal, honouring backslash
// escapes. An unterminated one ends with its line, which bounds the damage a
// stray quote in prose-like code can do.
func scanQuoted(line []byte, i int) int {
	q := line[i]
	for j := i + 1; j < len(line); j++ {
		switch line[j] {
		case '\\':
			j++
		case q:
			return j + 1
		}
	}
	return len(line)
}

// startsLineComment and startsBlockComment recognise the comment openers that
// must not be swallowed by a run of operators.
func startsLineComment(line []byte, i int) bool {
	return line[i] == '#' || line[i] == '/' && i+1 < len(line) && line[i+1] == '/'
}

func startsBlockComment(line []byte, i int) bool {
	return line[i] == '/' && i+1 < len(line) && line[i+1] == '*' ||
		bytes.HasPrefix(line[i:], []byte("<!--"))
}

func isIdentByte(c byte) bool {
	return isASCIILetter(c) || isASCIIDigit(c) || c == '_' || c == '$'
}

func isCodePunct(c byte) bool {
	return bytes.IndexByte([]byte("{}()[]<>+-*/%=!&|^~?:;,.@\\"), c) >= 0
}

// isCodeBoundary reports whether a byte can begin some other token, which is
// where a run of ordinary content has to stop.
func isCodeBoundary(c byte) bool {
	return c == ' ' || c == '\t' || c == '"' || c == '\'' || c == '`' ||
		c == '#' || isIdentByte(c) && !isASCIIDigit(c) || isCodePunct(c)
}

// lowerASCII folds a language word for the gate lookup, which is
// case-insensitive (spec §12.7).
func lowerASCII(s string) string {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= 'A' && c <= 'Z' {
			b := []byte(s)
			for ; i < len(b); i++ {
				if b[i] >= 'A' && b[i] <= 'Z' {
					b[i] |= 0x20
				}
			}
			return string(b)
		}
	}
	return s
}

// highlightLangs is the set of language words that enable highlighting
// (spec §12.7). Anything else renders as plain code.
var highlightLangs = map[string]bool{
	"bash": true, "c": true, "c#": true, "c++": true, "cc": true, "clj": true,
	"cljs": true, "cpp": true, "cs": true, "csharp": true, "css": true,
	"cxx": true, "dart": true, "elixir": true, "erl": true, "erlang": true,
	"ex": true, "exs": true, "f#": true, "fish": true, "fsharp": true,
	"go": true, "golang": true, "groovy": true, "haskell": true, "hs": true,
	"htm": true, "html": true, "java": true, "javascript": true, "js": true,
	"jsx": true, "json": true, "julia": true, "kotlin": true, "ksh": true,
	"kt": true, "kts": true, "lua": true, "matlab": true, "ml": true,
	"nim": true, "objc": true, "objective-c": true, "ocaml": true,
	"perl": true, "php": true, "pl": true, "ps1": true, "powershell": true,
	"pwsh": true, "py": true, "python": true, "r": true, "rb": true,
	"rs": true, "ruby": true, "rust": true, "scala": true, "sh": true,
	"shell": true, "sql": true, "swift": true, "toml": true, "ts": true,
	"tsx": true, "typescript": true, "vb": true, "vbnet": true, "xml": true,
	"yaml": true, "yml": true, "zig": true, "zsh": true,
}

// codeKeywords is the union of the keywords the supported languages share.
// A word outside it is ordinary content, which is the price of one scanner
// serving every language.
var codeKeywords = map[string]bool{
	"abstract": true, "and": true, "as": true, "assert": true, "async": true,
	"await": true, "base": true, "begin": true, "bool": true, "boolean": true,
	"break": true, "byte": true, "case": true, "catch": true, "char": true,
	"class": true, "const": true, "constructor": true, "continue": true,
	"data": true, "def": true, "default": true, "defer": true, "del": true,
	"delete": true, "do": true, "done": true, "double": true, "elif": true,
	"else": true, "elseif": true, "end": true, "enum": true, "esac": true,
	"event": true, "except": true, "export": true, "extends": true,
	"extern": true, "false": true, "fi": true, "final": true, "finally": true,
	"float": true, "fn": true, "for": true, "foreach": true, "from": true,
	"func": true, "function": true, "global": true, "go": true, "goto": true,
	"if": true, "impl": true, "implements": true, "import": true, "in": true,
	"include": true, "inline": true, "instanceof": true, "int": true,
	"interface": true, "internal": true, "is": true, "lambda": true,
	"let": true, "local": true, "lock": true, "long": true, "loop": true,
	"match": true, "mod": true, "module": true, "mut": true, "namespace": true,
	"new": true, "nil": true, "none": true, "not": true, "null": true,
	"nullptr": true, "object": true, "operator": true, "or": true,
	"override": true, "package": true, "params": true, "pass": true,
	"private": true, "protected": true, "pub": true, "public": true,
	"raise": true, "readonly": true, "record": true, "ref": true,
	"register": true, "return": true, "sealed": true, "select": true,
	"self": true, "short": true, "signed": true, "sizeof": true,
	"static": true, "string": true, "struct": true, "super": true,
	"switch": true, "synchronized": true, "template": true, "then": true,
	"this": true, "throw": true, "throws": true, "trait": true, "true": true,
	"try": true, "type": true, "typedef": true, "typeof": true, "union": true,
	"unless": true, "unsigned": true, "until": true, "use": true,
	"using": true, "val": true, "var": true, "virtual": true, "void": true,
	"volatile": true, "when": true, "where": true, "while": true,
	"with": true, "yield": true,
	// Capitalised spellings that several of the languages use.
	"False": true, "Nil": true, "None": true, "NULL": true, "True": true,
}
