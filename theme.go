package mdterm

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// ANSI color constants for better readability
const (
	// Reset
	ColorReset = "\x1b[0m"
	
	// Style modifiers
	StyleBold   = "\x1b[1m"
	StyleItalic = "\x1b[3m"
	
	// Standard colors
	ColorBlack   = "\x1b[30m"
	ColorRed     = "\x1b[31m"
	ColorGreen   = "\x1b[32m"
	ColorYellow  = "\x1b[33m"
	ColorBlue    = "\x1b[34m"
	ColorMagenta = "\x1b[35m"
	ColorCyan    = "\x1b[36m"
	ColorWhite   = "\x1b[37m"
	
	// Bright colors
	ColorBrightBlack   = "\x1b[90m"
	ColorBrightRed     = "\x1b[91m"
	ColorBrightGreen   = "\x1b[92m"
	ColorBrightYellow  = "\x1b[93m"
	ColorBrightBlue    = "\x1b[94m"
	ColorBrightMagenta = "\x1b[95m"
	ColorBrightCyan    = "\x1b[96m"
	ColorBrightWhite   = "\x1b[97m"
)

// Theme defines the color scheme for markdown rendering
type Theme struct {
	Name string
	
	// Text styles
	Reset  string
	Bold   string
	Italic string
	
	// Element colors
	Header       string // Header prefix (###)
	HeaderText   string // Header text content
	Code         string // Inline code and code blocks
	CodeFence    string // Code fence markers (```)
	CodeLanguage string // Language identifier in code blocks
	Link         string // Link text
	ListMarker   string // List bullets and numbers
}

// Predefined themes
var (
	// DarkTheme is optimized for dark terminal backgrounds
	DarkTheme = Theme{
		Name:         "dark",
		Reset:        ColorReset,
		Bold:         StyleBold,
		Italic:       StyleItalic,
		Header:       ColorBrightBlue,
		HeaderText:   StyleBold,
		Code:         ColorBrightYellow,
		CodeFence:    ColorBrightCyan,
		CodeLanguage: ColorBrightMagenta,
		Link:         ColorBrightBlue,
		ListMarker:   StyleBold,
	}
	
	// LightTheme is optimized for light terminal backgrounds
	LightTheme = Theme{
		Name:         "light",
		Reset:        ColorReset,
		Bold:         StyleBold,
		Italic:       StyleItalic,
		Header:       ColorBlue,
		HeaderText:   StyleBold,
		Code:         ColorYellow,
		CodeFence:    ColorCyan,
		CodeLanguage: ColorMagenta,
		Link:         ColorBlue,
		ListMarker:   StyleBold,
	}
	
	// DefaultTheme is determined automatically based on terminal background
	DefaultTheme Theme
)

// RGB represents a color in RGB format
type RGB struct {
	R, G, B uint8
}

// queryBackgroundColor queries the terminal for its background color using OSC 11
func queryBackgroundColor() (*RGB, error) {
	// Check if we're connected to a TTY
	if !isTerminal() {
		return nil, fmt.Errorf("not connected to a terminal")
	}
	
	// Save terminal state and prepare for raw mode
	oldState, err := makeRaw()
	if err != nil {
		return nil, err
	}
	defer restore(oldState)
	
	// Send OSC 11 query
	fmt.Print("\x1b]11;?\x07")
	
	// Read response with timeout
	response := make([]byte, 100)
	done := make(chan int)
	go func() {
		n, _ := os.Stdin.Read(response)
		done <- n
	}()
	
	select {
	case n := <-done:
		if n > 0 {
			return parseOSC11Response(response[:n])
		}
		return nil, fmt.Errorf("no response from terminal")
	case <-time.After(100 * time.Millisecond):
		return nil, fmt.Errorf("terminal does not support OSC 11 queries")
	}
}

// parseOSC11Response parses the OSC 11 response format: ESC]11;rgb:rrrr/gggg/bbbb ST
func parseOSC11Response(response []byte) (*RGB, error) {
	s := string(response)
	
	// Look for the rgb: pattern
	if idx := strings.Index(s, "rgb:"); idx != -1 {
		s = s[idx+4:]
		
		// Find the end of the response
		for i, ch := range s {
			if ch == '\x1b' || ch == '\x07' || ch == '\x1c' {
				s = s[:i]
				break
			}
		}
		
		// Parse RGB values (format: rrrr/gggg/bbbb)
		parts := strings.Split(s, "/")
		if len(parts) != 3 {
			return nil, fmt.Errorf("invalid color format")
		}
		
		// Convert hex values (take first 2 chars for 8-bit color)
		r, err1 := strconv.ParseUint(parts[0][:2], 16, 8)
		g, err2 := strconv.ParseUint(parts[1][:2], 16, 8)
		b, err3 := strconv.ParseUint(parts[2][:2], 16, 8)
		
		if err1 != nil || err2 != nil || err3 != nil {
			return nil, fmt.Errorf("failed to parse color values")
		}
		
		return &RGB{R: uint8(r), G: uint8(g), B: uint8(b)}, nil
	}
	
	return nil, fmt.Errorf("OSC 11 response not found")
}

// IsDark returns true if the color is considered dark
func (c *RGB) IsDark() bool {
	// Calculate brightness using standard formula
	brightness := (int(c.R) + int(c.G) + int(c.B)) / 3
	return brightness < 128
}

// AutoDetectTheme attempts to detect the terminal background and choose an appropriate theme
func AutoDetectTheme() Theme {
	color, err := queryBackgroundColor()
	if err != nil {
		// Default to dark theme if detection fails
		return DarkTheme
	}
	
	if color.IsDark() {
		return DarkTheme
	}
	return LightTheme
}

// init sets up the default theme
func init() {
	DefaultTheme = AutoDetectTheme()
}

// NewCustomTheme creates a new custom theme with the provided settings
func NewCustomTheme(name string) Theme {
	// Start with a copy of the dark theme and customize as needed
	theme := DarkTheme
	theme.Name = name
	return theme
}