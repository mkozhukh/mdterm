package mdterm

import (
	"strconv"
	"unicode/utf8"
)

// Character references (spec §9.8). The parser recognises the syntax and the
// renderer decodes the ones it knows; anything else stays verbatim.

// scanEntity reports the length of a syntactically valid character reference at
// the start of b, which must begin with an ampersand.
func scanEntity(b []byte) (int, bool) {
	if len(b) < 3 || b[0] != '&' {
		return 0, false
	}
	i := 1
	if b[i] == '#' {
		i++
		digits, hex := 0, false
		if i < len(b) && (b[i] == 'x' || b[i] == 'X') {
			hex = true
			i++
		}
		for i < len(b) && isHexOrDigit(b[i], hex) {
			i++
			digits++
		}
		limit := 8
		if hex {
			limit = 6
		}
		if digits == 0 || digits > limit || i >= len(b) || b[i] != ';' {
			return 0, false
		}
		return i + 1, true
	}
	if !isASCIILetter(b[i]) {
		return 0, false
	}
	for i < len(b) && (isASCIILetter(b[i]) || isASCIIDigit(b[i])) {
		i++
	}
	if i > 33 || i >= len(b) || b[i] != ';' {
		return 0, false
	}
	return i + 1, true
}

func isHexOrDigit(c byte, hex bool) bool {
	if isASCIIDigit(c) {
		return true
	}
	return hex && (c|0x20 >= 'a' && c|0x20 <= 'f')
}

// decodeEntity returns the UTF-8 text a character reference denotes. Unknown
// names and out-of-range code points keep their source form.
func decodeEntity(b []byte) (string, bool) {
	if len(b) < 3 || b[0] != '&' || b[len(b)-1] != ';' {
		return "", false
	}
	body := b[1 : len(b)-1]
	if body[0] == '#' {
		base, digits := 10, body[1:]
		if len(digits) > 0 && (digits[0] == 'x' || digits[0] == 'X') {
			base, digits = 16, digits[1:]
		}
		n, err := strconv.ParseUint(string(digits), base, 32)
		if err != nil {
			return "", false
		}
		r := rune(n)
		if r == 0 || r > utf8.MaxRune || (r >= 0xD800 && r <= 0xDFFF) {
			r = utf8.RuneError
		}
		return string(r), true
	}
	if s, ok := namedEntities[string(body)]; ok {
		return s, true
	}
	return "", false
}

// namedEntities covers the references that appear in ordinary prose. Names not
// listed here render verbatim, which is the documented fallback.
var namedEntities = map[string]string{
	"amp": "&", "AMP": "&", "lt": "<", "LT": "<", "gt": ">", "GT": ">",
	"quot": "\"", "QUOT": "\"", "apos": "'", "nbsp": " ",
	"iexcl": "¡", "cent": "¢", "pound": "£", "curren": "¤", "yen": "¥",
	"brvbar": "¦", "sect": "§", "uml": "¨", "copy": "©", "COPY": "©",
	"ordf": "ª", "laquo": "«", "not": "¬", "shy": "­", "reg": "®",
	"REG": "®", "macr": "¯", "deg": "°", "plusmn": "±", "sup2": "²",
	"sup3": "³", "acute": "´", "micro": "µ", "para": "¶", "middot": "·",
	"cedil": "¸", "sup1": "¹", "ordm": "º", "raquo": "»", "frac14": "¼",
	"frac12": "½", "frac34": "¾", "iquest": "¿", "times": "×", "divide": "÷",
	"Agrave": "À", "Aacute": "Á", "Acirc": "Â", "Atilde": "Ã", "Auml": "Ä",
	"Aring": "Å", "AElig": "Æ", "Ccedil": "Ç", "Egrave": "È", "Eacute": "É",
	"Ecirc": "Ê", "Euml": "Ë", "Igrave": "Ì", "Iacute": "Í", "Icirc": "Î",
	"Iuml": "Ï", "ETH": "Ð", "Ntilde": "Ñ", "Ograve": "Ò", "Oacute": "Ó",
	"Ocirc": "Ô", "Otilde": "Õ", "Ouml": "Ö", "Oslash": "Ø", "Ugrave": "Ù",
	"Uacute": "Ú", "Ucirc": "Û", "Uuml": "Ü", "Yacute": "Ý", "THORN": "Þ",
	"szlig": "ß", "agrave": "à", "aacute": "á", "acirc": "â", "atilde": "ã",
	"auml": "ä", "aring": "å", "aelig": "æ", "ccedil": "ç", "egrave": "è",
	"eacute": "é", "ecirc": "ê", "euml": "ë", "igrave": "ì", "iacute": "í",
	"icirc": "î", "iuml": "ï", "eth": "ð", "ntilde": "ñ", "ograve": "ò",
	"oacute": "ó", "ocirc": "ô", "otilde": "õ", "ouml": "ö", "oslash": "ø",
	"ugrave": "ù", "uacute": "ú", "ucirc": "û", "uuml": "ü", "yacute": "ý",
	"thorn": "þ", "yuml": "ÿ", "OElig": "Œ", "oelig": "œ", "Scaron": "Š",
	"scaron": "š", "Yuml": "Ÿ", "fnof": "ƒ", "circ": "ˆ", "tilde": "˜",
	"Alpha": "Α", "Beta": "Β", "Gamma": "Γ", "Delta": "Δ", "Epsilon": "Ε",
	"Zeta": "Ζ", "Eta": "Η", "Theta": "Θ", "Iota": "Ι", "Kappa": "Κ",
	"Lambda": "Λ", "Mu": "Μ", "Nu": "Ν", "Xi": "Ξ", "Omicron": "Ο",
	"Pi": "Π", "Rho": "Ρ", "Sigma": "Σ", "Tau": "Τ", "Upsilon": "Υ",
	"Phi": "Φ", "Chi": "Χ", "Psi": "Ψ", "Omega": "Ω",
	"alpha": "α", "beta": "β", "gamma": "γ", "delta": "δ", "epsilon": "ε",
	"zeta": "ζ", "eta": "η", "theta": "θ", "iota": "ι", "kappa": "κ",
	"lambda": "λ", "mu": "μ", "nu": "ν", "xi": "ξ", "omicron": "ο",
	"pi": "π", "rho": "ρ", "sigmaf": "ς", "sigma": "σ", "tau": "τ",
	"upsilon": "υ", "phi": "φ", "chi": "χ", "psi": "ψ", "omega": "ω",
	"ensp": " ", "emsp": " ", "thinsp": " ",
	"zwnj": "‌", "zwj": "‍", "lrm": "‎", "rlm": "‏",
	"ndash": "–", "mdash": "—", "lsquo": "‘", "rsquo": "’", "sbquo": "‚",
	"ldquo": "“", "rdquo": "”", "bdquo": "„", "dagger": "†", "Dagger": "‡",
	"bull": "•", "hellip": "…", "permil": "‰", "prime": "′", "Prime": "″",
	"lsaquo": "‹", "rsaquo": "›", "oline": "‾", "frasl": "⁄", "euro": "€",
	"trade": "™", "TRADE": "™", "larr": "←", "uarr": "↑", "rarr": "→",
	"darr": "↓", "harr": "↔", "crarr": "↵", "lArr": "⇐", "uArr": "⇑",
	"rArr": "⇒", "dArr": "⇓", "hArr": "⇔", "forall": "∀", "part": "∂",
	"exist": "∃", "empty": "∅", "nabla": "∇", "isin": "∈", "notin": "∉",
	"ni": "∋", "prod": "∏", "sum": "∑", "minus": "−", "lowast": "∗",
	"radic": "√", "prop": "∝", "infin": "∞", "ang": "∠", "and": "∧",
	"or": "∨", "cap": "∩", "cup": "∪", "int": "∫", "there4": "∴",
	"sim": "∼", "cong": "≅", "asymp": "≈", "ne": "≠", "equiv": "≡",
	"le": "≤", "ge": "≥", "sub": "⊂", "sup": "⊃", "nsub": "⊄",
	"sube": "⊆", "supe": "⊇", "oplus": "⊕", "otimes": "⊗", "perp": "⊥",
	"sdot": "⋅", "lceil": "⌈", "rceil": "⌉", "lfloor": "⌊", "rfloor": "⌋",
	"loz": "◊", "spades": "♠", "clubs": "♣", "hearts": "♥", "diams": "♦",
	"check": "✓", "cross": "✗", "star": "☆", "starf": "★",
}
