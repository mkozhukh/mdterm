package mdterm

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ANSI sequences used by the built-in themes.
const (
	ColorReset = "\x1b[0m"

	StyleBold      = "\x1b[1m"
	StyleDim       = "\x1b[2m"
	StyleItalic    = "\x1b[3m"
	StyleUnderline = "\x1b[4m"
	StyleReverse   = "\x1b[7m"
	StyleStrike    = "\x1b[9m"

	ColorBlack   = "\x1b[30m"
	ColorRed     = "\x1b[31m"
	ColorGreen   = "\x1b[32m"
	ColorYellow  = "\x1b[33m"
	ColorBlue    = "\x1b[34m"
	ColorMagenta = "\x1b[35m"
	ColorCyan    = "\x1b[36m"
	ColorWhite   = "\x1b[37m"

	ColorBrightBlack   = "\x1b[90m"
	ColorBrightRed     = "\x1b[91m"
	ColorBrightGreen   = "\x1b[92m"
	ColorBrightYellow  = "\x1b[93m"
	ColorBrightBlue    = "\x1b[94m"
	ColorBrightMagenta = "\x1b[95m"
	ColorBrightCyan    = "\x1b[96m"
	ColorBrightWhite   = "\x1b[97m"

	BgBlack       = "\x1b[40m"
	BgBlue        = "\x1b[44m"
	BgBrightBlack = "\x1b[100m"
	BgBrightWhite = "\x1b[107m"
)

// Style is the opening and closing sequence for one themed element. Both halves
// may be empty: rendering never depends on a slot being filled (spec §15).
//
// Because a reset clears every attribute, including enclosing ones, the renderer
// reapplies the still-active styles after emitting any Off.
type Style struct {
	On, Off string
}

func style(on string) Style { return Style{On: on, Off: ColorReset} }

// Theme names the semantic styles of spec §15.
type Theme struct {
	Name string

	// Block elements
	Heading1  Style // level one heading
	Heading   Style // levels two through six
	CodeBlock Style
	CodeLang  Style
	Rule      Style // thematic break
	Quote     Style // quote bar
	ListMark  Style

	// Inline elements
	Bold      Style
	Italic    Style
	Strike    Style
	Code      Style // inline code
	Link      Style // link label
	URL       Style // visible destination
	Image     Style
	Highlight Style
	Footnote  Style

	// Code highlighting token classes
	Keyword Style
	String  Style
	Comment Style
	Punct   Style

	// Tables
	TableBorder Style
	TableHeader Style

	// Admonitions, by normalized type, with Admonition as the fallback
	Admonition map[string]Style
}

// codeTokenStyle returns the style for one highlighted token class. The normal
// class has none of its own: it renders in the code block's base style.
func (t *Theme) codeTokenStyle(c hlClass) Style {
	switch c {
	case hlKeyword:
		return t.Keyword
	case hlString:
		return t.String
	case hlComment:
		return t.Comment
	case hlPunct:
		return t.Punct
	}
	return Style{}
}

// admonitionStyle returns the style for a normalized admonition type, falling
// back to the note style and then to an empty style.
func (t *Theme) admonitionStyle(kind string) Style {
	if s, ok := t.Admonition[kind]; ok {
		return s
	}
	if s, ok := t.Admonition["note"]; ok {
		return s
	}
	return Style{}
}

var (
	// DarkTheme is tuned for dark terminal backgrounds.
	DarkTheme = Theme{
		Name:        "dark",
		Heading1:    style(StyleBold + ColorBrightWhite + BgBlue),
		Heading:     style(StyleBold + ColorBrightBlue),
		CodeBlock:   style(ColorBrightWhite),
		CodeLang:    style(ColorBlack + BgBrightBlack),
		Rule:        style(StyleDim),
		Quote:       style(StyleDim + ColorBrightBlack),
		ListMark:    style(StyleDim),
		Bold:        style(StyleBold),
		Italic:      style(StyleItalic),
		Strike:      style(StyleStrike),
		Code:        style(ColorBrightYellow),
		Link:        style(StyleBold + StyleUnderline + ColorBrightBlue),
		URL:         style(ColorBlue),
		Image:       style(StyleBold + ColorBrightMagenta),
		Highlight:   style(StyleReverse),
		Footnote:    style(ColorBlue),
		Keyword:     style(ColorBrightMagenta),
		String:      style(ColorBrightGreen),
		Comment:     style(StyleDim),
		Punct:       style(ColorBrightCyan),
		TableBorder: style(StyleDim),
		TableHeader: style(StyleBold),
		Admonition: map[string]Style{
			"note":      style(ColorBrightCyan),
			"tip":       style(ColorBrightGreen),
			"important": style(ColorBrightMagenta),
			"warning":   style(ColorBrightYellow),
			"caution":   style(ColorBrightRed),
		},
	}

	// LightTheme is tuned for light terminal backgrounds.
	LightTheme = Theme{
		Name:        "light",
		Heading1:    style(StyleBold + ColorBrightWhite + BgBlue),
		Heading:     style(StyleBold + ColorBlue),
		CodeBlock:   style(ColorBlack),
		CodeLang:    style(ColorWhite + BgBrightWhite),
		Rule:        style(StyleDim),
		Quote:       style(StyleDim + ColorBlack),
		ListMark:    style(StyleDim),
		Bold:        style(StyleBold),
		Italic:      style(StyleItalic),
		Strike:      style(StyleStrike),
		Code:        style(ColorRed + BgBrightWhite),
		Link:        style(StyleBold + StyleUnderline + ColorBlue),
		URL:         style(ColorBlue),
		Image:       style(StyleBold + ColorMagenta),
		Highlight:   style(StyleReverse),
		Footnote:    style(ColorBlue),
		Keyword:     style(ColorMagenta),
		String:      style(ColorGreen),
		Comment:     style(StyleDim),
		Punct:       style(ColorCyan),
		TableBorder: style(StyleDim),
		TableHeader: style(StyleBold),
		Admonition: map[string]Style{
			"note":      style(ColorCyan),
			"tip":       style(ColorGreen),
			"important": style(ColorMagenta),
			"warning":   style(ColorYellow),
			"caution":   style(ColorRed),
		},
	}

	// PlainTheme renders structure without any colour, for pipes and log files.
	PlainTheme = Theme{Name: "plain"}
)

var (
	themeOnce     sync.Once
	detectedTheme Theme
)

// defaultTheme returns the theme used when the caller supplies none. Detection
// queries the terminal, so it runs at most once per process and only when a
// session needs it; it never runs at package initialisation.
func defaultTheme() Theme {
	themeOnce.Do(func() { detectedTheme = AutoDetectTheme() })
	return detectedTheme
}

// AutoDetectTheme picks a theme from the terminal background colour, falling
// back to DarkTheme when the terminal does not answer.
func AutoDetectTheme() Theme {
	color, err := queryBackgroundColor()
	if err != nil {
		return DarkTheme
	}
	if color.IsDark() {
		return DarkTheme
	}
	return LightTheme
}

// RGB is a colour reported by the terminal.
type RGB struct {
	R, G, B uint8
}

// IsDark reports whether the colour reads as a dark background.
func (c *RGB) IsDark() bool {
	brightness := (int(c.R) + int(c.G) + int(c.B)) / 3
	return brightness < 128
}

// osc11Timeout bounds the wait for a terminal that may never answer.
const osc11Timeout = 100 * time.Millisecond

// osc11ResponseMax bounds the response read, which is one short escape sequence.
const osc11ResponseMax = 100

// queryBackgroundColor asks the terminal for its background colour with OSC 11.
//
// Standard input is read only once it is known to hold bytes, so the query
// never leaves a read outstanding. That matters because a document arrives on
// standard input too: a reader that outlived a query the terminal ignored would
// consume the start of it (spec §18.1).
func queryBackgroundColor() (*RGB, error) {
	// The query goes to stdout and its answer comes back on stdin, so both have
	// to be the terminal before anything is written or consumed.
	if !isTerminal() || !isTerminalIn() {
		return nil, fmt.Errorf("not connected to a terminal")
	}

	oldState, err := makeRaw()
	if err != nil {
		return nil, err
	}
	defer restore(oldState)

	if _, err := fmt.Fprint(os.Stdout, "\x1b]11;?\x07"); err != nil {
		return nil, err
	}

	ready, err := waitReadable(osc11Timeout)
	if err != nil {
		return nil, err
	}
	if !ready {
		return nil, fmt.Errorf("terminal does not support OSC 11 queries")
	}

	response := make([]byte, osc11ResponseMax)
	n, err := os.Stdin.Read(response)
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, fmt.Errorf("no response from terminal")
	}
	return parseOSC11Response(response[:n])
}

// parseOSC11Response reads a response of the form ESC ]11;rgb:rr/gg/bb ST.
func parseOSC11Response(response []byte) (*RGB, error) {
	s := string(response)

	idx := strings.Index(s, "rgb:")
	if idx < 0 {
		return nil, fmt.Errorf("OSC 11 response not found")
	}
	s = s[idx+4:]
	for i, ch := range s {
		if ch == '\x1b' || ch == '\x07' || ch == '\x1c' {
			s = s[:i]
			break
		}
	}

	parts := strings.Split(s, "/")
	if len(parts) != 3 {
		return nil, fmt.Errorf("invalid color format")
	}
	var v [3]uint8
	for i, part := range parts {
		c, err := parseHexComponent(part)
		if err != nil {
			return nil, err
		}
		v[i] = c
	}
	return &RGB{R: v[0], G: v[1], B: v[2]}, nil
}

// parseHexComponent converts one OSC 11 colour component to eight bits.
// Components are one to four hex digits wide; a single digit is doubled, the way
// X11 colour specifications are read.
func parseHexComponent(part string) (uint8, error) {
	if len(part) == 0 || len(part) > 4 {
		return 0, fmt.Errorf("invalid color component %q", part)
	}
	n, err := strconv.ParseUint(part, 16, 16)
	if err != nil {
		return 0, fmt.Errorf("invalid color component %q", part)
	}
	switch len(part) {
	case 1:
		return uint8(n)<<4 | uint8(n), nil
	case 2:
		return uint8(n), nil
	case 3:
		return uint8(n >> 4), nil
	default:
		return uint8(n >> 8), nil
	}
}
