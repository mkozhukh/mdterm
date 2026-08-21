package mdterm

// Structural event model (spec §7).
//
// The parser communicates with the renderer through five event forms: enter
// block, leave block, enter span, leave span, and typed text. There is no
// document tree; events are consumed as they are produced.
//
// Payload slices handed to a handler are only valid for the duration of the
// call. A handler that needs to retain bytes must copy them.

type blockKind uint8

const (
	blockDocument blockKind = iota
	blockQuote
	blockUnorderedList
	blockOrderedList
	blockItem
	blockThematicBreak
	blockHeading
	blockCode
	blockHTML
	blockParagraph
	blockTable
	blockTableHead
	blockTableBody
	blockTableRow
	blockTableHeadCell
	blockTableCell
	blockAdmonition
	blockFootnoteSection
	blockFootnoteDef
	blockRefSection
)

var blockNames = [...]string{
	blockDocument:        "document",
	blockQuote:           "quote",
	blockUnorderedList:   "ul",
	blockOrderedList:     "ol",
	blockItem:            "item",
	blockThematicBreak:   "hr",
	blockHeading:         "heading",
	blockCode:            "code",
	blockHTML:            "html",
	blockParagraph:       "para",
	blockTable:           "table",
	blockTableHead:       "thead",
	blockTableBody:       "tbody",
	blockTableRow:        "tr",
	blockTableHeadCell:   "th",
	blockTableCell:       "td",
	blockAdmonition:      "admonition",
	blockFootnoteSection: "footnotes",
	blockFootnoteDef:     "footnote",
	blockRefSection:      "references",
}

func (k blockKind) String() string {
	if int(k) < len(blockNames) && blockNames[k] != "" {
		return blockNames[k]
	}
	return "block?"
}

type spanKind uint8

const (
	spanEmphasis spanKind = iota
	spanStrong
	spanStrike
	spanCode
	spanLink
	spanImage
	spanFootnoteRef
	spanHighlight
	spanRefLink
	spanRefImage
)

var spanNames = [...]string{
	spanEmphasis:    "em",
	spanStrong:      "strong",
	spanStrike:      "strike",
	spanCode:        "code",
	spanLink:        "link",
	spanImage:       "image",
	spanFootnoteRef: "fnref",
	spanHighlight:   "mark",
	spanRefLink:     "reflink",
	spanRefImage:    "refimage",
}

func (k spanKind) String() string {
	if int(k) < len(spanNames) && spanNames[k] != "" {
		return spanNames[k]
	}
	return "span?"
}

type textKind uint8

const (
	textNormal textKind = iota
	textNull
	textHardBreak
	textSoftBreak
	textEntity
	textCode
	textHTML
)

var textNames = [...]string{
	textNormal:    "text",
	textNull:      "null",
	textHardBreak: "hardbreak",
	textSoftBreak: "softbreak",
	textEntity:    "entity",
	textCode:      "codetext",
	textHTML:      "htmltext",
}

func (k textKind) String() string {
	if int(k) < len(textNames) && textNames[k] != "" {
		return textNames[k]
	}
	return "text?"
}

// blockDetail carries the per-block information of spec §7.1. Fields are only
// meaningful for the block kinds that define them; later stages extend it.
type blockDetail struct {
	Level     int    // heading level, 1..6
	FenceChar byte   // code fence character, 0 for an indented code block
	Info      string // code block info string, verbatim
	Lang      string // first word of Info

	// Containers
	Marker  byte   // list: source bullet character or ordered delimiter
	Start   int    // ordered list: start number
	Loose   bool   // list item: separate it from the previous one (spec §8.6)
	Task    bool   // list item: carries a task checkbox
	Checked bool   // list item: the checkbox is ticked
	Admon   string // admonition: normalized type

	// Tables
	Align tableAlign // table cell: column alignment

	// Deferred sections
	Label string // footnote definition: raw label
}

// spanDetail carries the per-span information of spec §7.2. It is a placeholder
// until inline parsing lands.
type spanDetail struct {
	Dest     string
	Title    string
	Label    string
	Autolink bool
}

// handler consumes parser events. The renderer is the production implementation;
// tests use a recording handler.
type handler interface {
	enterBlock(k blockKind, d *blockDetail) error
	leaveBlock(k blockKind) error
	enterSpan(k spanKind, d *spanDetail) error
	leaveSpan(k spanKind) error
	text(k textKind, b []byte) error
}
