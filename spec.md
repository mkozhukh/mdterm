# Streaming Markdown-to-Terminal Formatter Specification

## 1. Purpose

This document specifies a streaming utility that accepts Markdown bytes over time and emits styled terminal output as soon as the meaning of those bytes is stable. It is intended to be complete enough to guide an independent implementation.

The utility is a renderer, not an editor, pager, or terminal user interface. Its core responsibilities are:

- accept an arbitrarily chunked Markdown byte stream;
- parse CommonMark block and inline structure with the extensions listed here;
- preserve correct results when tokens, line endings, and markup constructs cross input-chunk boundaries;
- emit terminal-oriented text and control sequences incrementally;
- retain only input that may still be reinterpreted, plus explicitly deferred structures;
- finish all open structures and emit deferred material when end of input is declared.

The specification describes observable behavior and required state transitions. It does not prescribe data structures, programming language, parser generator, or particular functions.

## 2. Normative language

The words **must**, **must not**, **should**, **should not**, and **may** are normative.

A conforming implementation must produce the same visible presentation and the same structural decisions regardless of how the same byte sequence is divided into input chunks. Output callback boundaries do not have to be identical, because output may be coalesced.

## 3. Scope and profile

### 3.1 Input dialect

The active dialect is CommonMark with the following extensions enabled:

- pipe tables;
- strikethrough;
- task-list items;
- permissive URL, `www`, and email autolinks;
- footnotes;
- blockquote-style admonitions;
- inline highlight spans delimited by paired double equals signs.

Standard CommonMark HTML blocks and inline HTML are enabled.

The following optional syntaxes are not active in this profile and must remain literal unless they have another meaning in CommonMark or the active extensions:

- wiki links;
- LaTeX math spans;
- underscore-as-underline mode;
- paired-pipe spoiler spans;
- caret superscript spans;
- single-tilde subscript mode;
- forced conversion of every soft break into a hard break.

Underscores therefore retain their normal emphasis meaning. Tildes are governed by the enabled strikethrough rules. Paired pipes remain available to table syntax.

### 3.2 Output target

The output is UTF-8 terminal text containing:

- visible Unicode text;
- Select Graphic Rendition sequences for styling;
- optional OSC 8 sequences for clickable hyperlinks;
- cursor movement and display-clearing sequences when a streamed table must be repainted.

The core renderer does not pace output, page it, or append a process-level epilogue. A command-line adapter may add pacing and a final safety reset, but those behaviors are outside the Markdown pipeline.

### 3.3 Design priorities

The priority order is:

1. never retract ordinary already-visible text;
2. make parsing invariant to input chunking;
3. emit stable content early;
4. bound memory by unresolved input and explicitly buffered features rather than total ordinary document length;
5. preserve terminal styling across nested structures and incremental callbacks.

Tables are the deliberate exception to the no-retraction rule: a table may repaint its own already-rendered lines when a later row increases a column width.

## 4. External contract

### 4.1 Session creation

A rendering session is created with:

- a terminal width in display columns, where zero or a non-positive value means no width limit;
- an output sink receiving byte ranges and their lengths;
- opaque caller context passed back to that sink;
- OSC 8 hyperlinks enabled by default, with an option to disable them before or during the session.

Creation must initialize both parser and renderer state. It must also logically open the document block immediately, even if no input is ever supplied.

### 4.2 Input writes

Each write supplies a byte range and a non-negative length. The bytes are not required to end at a character, token, line, or block boundary. A zero-length write is a successful no-op. A nonzero length with no data is invalid.

Input is treated as UTF-8 for display-width calculation and terminal output. Markdown recognition below the Unicode character-class layer is byte-oriented and ASCII-compatible. Embedded null bytes are allowed and are rendered as the Unicode replacement character.

Writes may cause zero or more output calls. A write ending in the middle of a line normally produces no parser progress for that partial line.

### 4.3 Close

Closing a session has three semantic phases:

1. treat the trailing partial line, if any, as a complete final line;
2. close the current leaf and every open container, then emit deferred footnote and link-reference sections;
3. close the document, flush any trailing partial output line, and release all session state.

Closing a null or already-absent handle may be treated as success. After a real close, the handle is invalid.

### 4.4 Errors

Invalid arguments, allocation failure, parser failure, renderer failure, or an abort requested by a downstream callback must produce a non-success result. Once the renderer records a fatal failure, it must stop producing further ordinary output. Cleanup must remain safe after failure.

The output sink itself is byte-oriented and need not return a result. Integrations that require sink error propagation should wrap it with state visible to the session.

## 5. End-to-end pipeline

The logical pipeline is:

| Stage | Input | Output | Persistent state |
|---|---|---|---|
| Stream ingestion | arbitrary byte chunks | complete logical lines | trailing partial line and possible split CRLF |
| Block parser | complete lines plus container context | block open/close events and inline candidates | open containers, current leaf, small lookahead |
| Inline parser | retained paragraph windows or complete leaf text | span open/close events and typed text | unresolved delimiter frontier |
| Terminal renderer | block, span, and text events | styled terminal bytes | style stacks, spacing, link, quote, code, HTML, and table state |
| Output coalescer | small rendered writes | sink callbacks | one bounded partial output line |

There is no document abstract syntax tree and no ordinary whole-document render pass. Structural events are consumed directly by the renderer.

## 6. Line ingestion

### 6.1 Line endings

LF, CRLF, and lone CR are recognized as line endings. CRLF is one ending even when CR is the final byte of one write and LF is the first byte of the next. A CR at the end of available non-final input must therefore be held until another byte or end of input arrives.

The parser processes only through the last complete line available in a normal write. At close it processes all remaining bytes as the final line.

Semantic line-break events use a normalized newline payload. Verbatim code and HTML text retain line-oriented content as described in their sections.

### 6.2 Chunk invariance

Feeding a document byte by byte, one line at a time, or in a single write must lead to the same parser event sequence except for output-call grouping. In particular:

- a delimiter split across chunks must still resolve;
- a CRLF split across chunks must remain one ending;
- a fenced-code closing fence split across chunks must close correctly;
- an HTML comment, declaration, processing instruction, or CDATA terminator split across callbacks must preserve scanner state;
- retained offsets must remain valid if processed buffer prefixes are discarded.

### 6.3 Reclamation

After complete lines have been processed, bytes that cannot affect future decisions should be discarded. Live offsets into retained input must be rebased or represented independently.

Ordinary closed blocks, emitted code/HTML lines, and committed paragraph prefixes must not keep the full preceding document alive. The implementation may still retain:

- the partial input line;
- the ambiguous tail of the current paragraph;
- open block metadata;
- stored link and footnote definitions;
- an active table's cells and rows;
- an unfinished highlighter or HTML-scanner token;
- a bounded partial rendered line.

## 7. Structural event model

The parser communicates through five event forms:

- enter block;
- leave block;
- enter span;
- leave span;
- typed text.

Event payload strings are length-delimited and must not be assumed to be null-terminated. Payload storage only needs to remain valid for the duration of the callback.

Any event consumer must tolerate zero-length block bodies and adjacent text events of the same type. It must not rely on callback boundaries matching source tokens or rendered lines.

### 7.1 Block vocabulary

| Block | Meaning | Detail supplied when relevant |
|---|---|---|
| Document | Root of the stream | none |
| Block quote | Quoted container | none |
| Unordered list | List container | tightness and source bullet marker |
| Ordered list | List container | start number, tightness, and source delimiter |
| List item | Item container | task status, task marker, and source offset when available |
| Thematic break | Standalone horizontal rule | none |
| Heading | ATX or Setext heading | level from one through six |
| Code block | Fenced or indented verbatim block | fence character, full info string, and first info word as language |
| HTML block | Raw HTML block | none |
| Paragraph | Inline-content leaf | none |
| Table | Pipe-table container | column count may be unavailable at the table opener in streaming mode |
| Table head/body | Table sections | none |
| Table row | Row container | none |
| Header/data cell | Cell container | alignment |
| Admonition | Typed quote-like container | normalized type |
| Footnote section | Deferred container emitted at close | none |
| Footnote definition | One deferred definition | raw label and optional numbering metadata |
| Reference section | Deferred link-definition container emitted at close | none |

Block containers must be properly nested. Leaves must close before a conflicting leaf or container transition is emitted.

### 7.2 Span vocabulary

The active profile emits:

| Span | Meaning | Detail |
|---|---|---|
| Emphasis | italic emphasis | none |
| Strong | bold emphasis | none |
| Strikethrough | deleted text | none |
| Inline code | code span | none |
| Link | inline destination or autolink | decoded-capable destination, optional title, autolink flag |
| Image | inline image | source and optional title; nested events carry alt text |
| Footnote reference | self-contained reference | raw label; numbering metadata is not authoritative in streaming mode |
| Highlight | marked text | none |
| Unresolved reference link | streamed reference-use hint | source lookup label |
| Unresolved reference image | streamed reference-image hint | source lookup label |

Span enter and leave events must be balanced inside the inline range that is committed. Source delimiters themselves are not emitted when a span resolves. Unmatched delimiters are ordinary text when the paragraph finally closes.

Footnote-reference spans are self-contained: enter and leave are adjacent, with no text event between them. The renderer obtains the visible label from span detail.

### 7.3 Typed text vocabulary

| Text type | Meaning |
|---|---|
| Normal | ordinary visible content |
| Null character | one source null, to be shown as U+FFFD |
| Hard break | semantic forced line break |
| Soft break | source newline inside a paragraph |
| Entity | source character reference, decoded by the renderer if known |
| Code | inline or block code content |
| HTML | raw HTML construct or HTML block bytes |

Both hard and soft breaks render as terminal newlines in this profile. Their distinction remains in the parser protocol so another renderer can choose a different presentation.

## 8. Block parsing

### 8.1 Container phase

Each complete line is first interpreted against the stack of open containers. Block quotes, list containers, list items, and admonitions may continue, close, be replaced by siblings, or gain children.

When a line no longer belongs to one or more open containers, the current leaf must close before those containers close. When new containers begin, their enter events occur before their child leaf content is committed.

Nested lists retain independent ordered/unordered state and numbering. List item markers are structural and are not passed as ordinary paragraph text. Task markers at the beginning of eligible list-item content are likewise removed from the text and attached to the item detail.

### 8.2 Leaf classification

After container prefixes and indentation are accounted for, a line is classified as one of:

- blank;
- thematic break;
- ATX heading;
- Setext underline;
- indented code;
- fenced code;
- HTML block content;
- ordinary text;
- table delimiter row;
- table body row.

Recognition and precedence must follow CommonMark and the enabled extensions. A blank line closes the current leaf. A line that enforces a new block closes the prior leaf first. A one-line thematic break or ATX heading is opened, rendered, and closed as soon as its complete line has been analyzed.

### 8.3 Paragraphs and delayed commitment

Paragraphs are the central streaming case. A paragraph begins as ordinary text, but later input can reinterpret its tail as:

- a Setext heading;
- a table header followed by a delimiter row;
- a multiline inline span;
- a link or footnote definition at the start of the block.

The parser must retain an ambiguous suffix and may emit only the prefix that future lines cannot change.

The last paragraph line is always held for one-line Setext and table lookahead. The hold boundary moves earlier when required by unresolved or cross-boundary inline delimiters, an unmatched backtick run, a trailing backslash that may become a hard break, a reference-like paragraph beginning with an opening bracket, or container context whose tight/loose decision is not yet stable.

When another line arrives, the retained window is reanalyzed. Previously committed bytes must not be emitted again. Once a delimiter pair and its content are entirely within the safe range, its span events and text may be emitted.

### 8.4 Delayed paragraph block events

Streaming paragraph events intentionally differ from a conventional tree walk:

- safe leading paragraph text may be emitted before the paragraph enter event;
- span events in a safe prefix may also occur before the paragraph enter event;
- the paragraph enter event is emitted when the leaf type is committed, immediately before its still-retained tail is flushed;
- the paragraph leave event follows the tail.

This ordering prevents an early paragraph opener from becoming incorrect if the block is later retyped as a heading or table. The terminal renderer must therefore treat text and span events as capable of starting pending paragraph presentation before a paragraph enter callback occurs.

If all content is held, the observable order remains the familiar enter-block, spans/text, leave-block sequence.

### 8.5 Setext headings

A valid Setext underline retypes the current text leaf as a level-one or level-two heading and closes it. For a single-line heading, no paragraph text is emitted before the underline arrives.

Only the most recent line is guaranteed to be held for Setext lookahead. In a multiline candidate, earlier safe lines may already have been emitted as paragraph content. The accepted streaming behavior is therefore that only the final line becomes the heading when the underline arrives. This is an intentional divergence from a batch parser that can reinterpret every preceding paragraph line.

### 8.6 Lists and tightness

List containers and items stream as their markers are recognized. A list's final tight/loose status can depend on later blank lines. The first item paragraph may therefore be emitted without a paragraph wrapper under the initial tight assumption.

If later input proves the list loose, the renderer must insert the line separation that the missing paragraph close would have produced before the next affected block or item. The difference is structural; visible terminal content must remain coherent.

Ordered-list display begins at the parsed start number. Subsequent displayed item numbers advance sequentially, independent of the literal numbers on later source markers. Nested lists save and restore the parent counter.

### 8.7 Fenced code blocks

A fenced code block opens as soon as the opening fence line is complete. The opening and closing fence lines are not emitted as code text.

The info string is parsed into a full attribute and a language attribute equal to its first word. The renderer may display the language and uses it to decide whether highlighting is active.

Every content line is emitted as code text as soon as the line is final. Newline bytes are included in code text rather than represented by break events. The block closes when a valid closing fence is recognized or at end of input.

### 8.8 Indented code blocks

Indented code opens when the indentation rules select it. Content indentation is removed according to CommonMark rules, and code text is emitted line by line.

Blank lines inside an indented code block are tentatively retained. They are emitted only when later nonblank code proves they are interior. Trailing blank lines are discarded when the block closes. This avoids needing to retract trailing whitespace.

### 8.9 HTML blocks

An HTML block opens once its CommonMark block start condition is recognized. Its lines are emitted immediately as HTML text and Markdown inside the block is not parsed as Markdown. The block closes according to the matching CommonMark HTML-block rule, on a separating blank where applicable, or at end of input.

HTML construct scanning retains whether it is inside a comment, CDATA section, processing instruction, or declaration across callbacks.

### 8.10 Tables

A pipe table is recognized only when an ordinary paragraph contains exactly one not-yet-committed candidate header line followed by a valid delimiter row. A paragraph with earlier committed lines cannot retroactively turn its later lines into a table.

When the delimiter arrives:

- the paragraph is retyped as a table;
- column count and alignment are derived from the delimiter;
- the table, head, header row, and header cells are emitted;
- the delimiter row itself is not emitted;
- subsequent valid table rows are split and emitted immediately as body rows;
- the body container opens only if a body row exists;
- leaving table-row syntax closes the body and table before the new block is processed.

Escaped pipes and pipes inside resolved inline constructs are not cell boundaries. Leading and trailing pipes are optional where the table grammar permits them. Cell-edge whitespace is trimmed. Missing cells are emitted as empty cells through the declared column count; extra cells beyond that count are ignored.

### 8.11 Link and footnote definitions

A paragraph or Setext candidate beginning with an opening bracket is held until block close if it may contain link-reference or footnote definitions. Definitions are consumed from the start of that block and do not render at their source position.

Multiline definition syntax follows CommonMark-style continuation and title rules. Normalized labels are used for duplicate detection. The first definition for a normalized label wins.

Definition-owned strings and bodies must survive input-buffer reclamation because they are emitted only at end of input.

## 9. Inline parsing

### 9.1 Analysis model

Inline parsing occurs over a complete leaf or a retained paragraph window. It has three logical phases:

1. collect characters that may be escapes, whitespace normalization points, delimiters, entities, HTML boundaries, brackets, or autolink boundaries;
2. resolve candidates in grammar precedence order while excluding regions already claimed by stronger constructs;
3. walk resolved markers and emit alternating text and span events for the currently safe byte range.

An implementation may use another algorithm if it produces equivalent decisions and preserves the streaming frontier.

### 9.2 Escapes and whitespace

A backslash escape suppresses the special meaning of an escapable punctuation character and emits the character without the backslash. A backslash immediately before a line ending produces a hard break.

Two or more trailing spaces before a paragraph newline produce a hard break. Other paragraph newlines produce soft breaks. Nontrivial internal whitespace is preserved by default except for the exact normalization required inside code spans and Markdown attributes.

### 9.3 Emphasis and strikethrough

Asterisk and underscore runs resolve as emphasis or strong emphasis according to CommonMark flanking and rule-of-three behavior. A residual odd marker opens or closes emphasis; pairs open or close strong spans. Nesting must close in the reverse structural order selected by the delimiter algorithm.

Matching runs of one or two tildes resolve as strikethrough under their whitespace/flanking rules. Opener and closer lengths must match; longer runs and runs that cannot be paired remain literal. Inline delimiters do not cross a paragraph boundary.

### 9.4 Inline code

Backtick runs pair only with a run of the same length. Delimiters disappear. Internal line endings become single spaces. Leading and trailing space normalization follows CommonMark code-span rules.

An unmatched backtick run cannot be emitted merely because its current line ended: a later line in the same paragraph may close it. The retained window must extend back to the unresolved run. At paragraph close, an unmatched run is emitted literally.

### 9.5 Links and images

Inline links and images are resolved without waiting for document end because their destinations and optional titles are present in the construct. Link text and image alt text may contain nested inline spans permitted by CommonMark.

Attributes preserve substring types so entities and null characters can be decoded correctly. Autolinks carry an autolink flag. Email destinations receive a mail scheme when absent; bare `www` destinations receive a web scheme for hyperlink metadata.

Permissive autolinks recognize suitable URL, `www`, and email forms without angle brackets. Boundary punctuation and balanced closing punctuation must be excluded according to the permissive-autolink rules.

### 9.6 Reference links and images

Reference definitions may occur after their uses, so true resolution cannot be streamed without delaying arbitrary document content. This profile chooses immediate, unresolved reference hints:

- full, collapsed, and shortcut reference links produce an unresolved-reference-link span;
- reference images produce an unresolved-reference-image span;
- the visible label or alt content is emitted inside the span;
- the lookup label is included in span detail;
- existence of a matching definition is not required;
- inline links and inline images remain normal resolved spans.

At end of input, retained definitions are emitted separately in source-definition order. The renderer does not go back and modify earlier hints.

### 9.7 Footnotes

Every syntactically valid footnote reference produces an immediate self-contained span, whether or not a matching definition exists. It does not emit its source label as normal text.

Because definitions are not available during early references, numeric identity and same-label reference counts are not a reliable streaming contract. The raw label is authoritative for terminal presentation.

All retained first definitions are emitted at end of input in definition order, including definitions never referenced. This intentionally differs from a batch strategy that emits only referenced definitions in first-reference order.

### 9.8 Entities and nulls

Syntactically recognized named, decimal, and hexadecimal character references are emitted as entity text events. The renderer decodes known valid entities to UTF-8. Unknown or malformed references remain verbatim.

Each embedded null produces a null-character event and is rendered as U+FFFD.

### 9.9 Inline HTML

Inline HTML is emitted as HTML text rather than reparsed as Markdown. Recognized presentation tags are interpreted by the terminal renderer; unsupported or incomplete tags are shown verbatim.

The recognized presentation set is:

- links with `href`;
- bold tags;
- italic tags;
- strikethrough tags;
- code and keyboard tags;
- line breaks;
- images with `src` and `alt`.

Tag and attribute names are matched case-insensitively. Attribute entities are decoded. Unsupported attributes do not affect output.

### 9.10 Highlight spans

Paired double equals delimiters create a highlight span when flanking rules permit it. The delimiters disappear and nested supported inline content retains both its own style and the enclosing highlight style.

## 10. End-of-input processing

End of input is a semantic event, not merely resource destruction. The parser must perform the following in order:

1. analyze the trailing unterminated line;
2. close the current table or leaf;
3. flush any held paragraph tail, treating unresolved marks as literal;
4. close every open child container;
5. finalize retained definition indexes;
6. emit the footnote section if at least one footnote definition was retained;
7. emit the reference section if at least one link definition was retained;
8. leave the document block;
9. allow stateful renderer subsystems to flush their final tokens;
10. deliver any rendered bytes held in the partial-line output spool.

Empty input therefore produces a document enter and document leave structurally, but no visible terminal text from the core renderer.

## 11. Terminal rendering model

### 11.1 Renderer state

The renderer must maintain independent state for:

- pending inter-block spacing;
- blockquote and admonition depth and line-prefix need;
- nested list kind, depth, and ordered counters;
- block-level styles;
- nested emphasis counts;
- isolated styles such as link, code, image, highlight, and footnote;
- the current Markdown or HTML link destination;
- code-block language and incremental highlighting;
- HTML construct scanning;
- reference-definition line accumulation;
- the active table and its cells;
- the last emitted byte;
- output failure and partial-line coalescing.

### 11.2 Style restoration

Terminal resets clear all SGR attributes, including enclosing ones. Every close or transition that emits a reset must therefore reapply all still-active outer styles in a stable order:

1. innermost active block style;
2. active isolated span styles from outermost to innermost;
3. hidden-content style if such an optional mode is ever enabled;
4. combined emphasis attributes.

Emphasis attributes are tracked as nesting counts rather than as a simple stack so bold, italic, strike, and underline can be recomposed after resets. Excessive nesting may be capped defensively, but closing events must never underflow the counts.

Isolated styles form a bounded stack. Opening one first restores the outer context, then applies the new style. Closing one emits its suffix, removes it, and reapplies what remains. This is required for cases such as emphasis inside a link, code inside a link, a link inside emphasis, and strong text inside highlight.

### 11.3 Output coalescing

Small renderer writes should be accumulated and delivered to the sink once a rendered newline completes the spool. The spool must also flush when full, before a direct oversized write, and at renderer destruction.

This is a latency and callback-cost optimization only. Consumers must treat sink chunks as arbitrary byte ranges. A sink chunk may contain multiple parser events, and a very long rendered line may be split.

While a table cell is open, renderer output must be redirected to that cell's buffer rather than to the external sink. This includes style sequences and hyperlink metadata.

### 11.4 Inter-block spacing

Paragraphs, headings, code blocks, thematic breaks, block quotes, admonitions, tables, and deferred sections terminate their visible content with a newline and arm a pending blank-line separator where appropriate.

The blank separator is lazy: it is emitted immediately before the next visible block content, text event, or span opener. It is not emitted merely because end of document arrives. This avoids trailing blank lines while preserving one empty line between major blocks.

Because streamed paragraph text can precede paragraph enter, text and span entry paths must both flush pending spacing. Inside a quote, a blank separator is itself prefixed with the quote bar.

## 12. Block presentation

### 12.1 Document and paragraphs

The document has no direct decoration. Paragraph source markers do not appear. Soft and hard breaks both produce new terminal lines. A paragraph close emits one newline and schedules separation before the next major block.

### 12.2 Headings

Heading content receives a level-specific style.

- Level one is shown without a visible hash prefix and uses the strongest high-contrast heading style.
- Levels two through six are prefixed by their level count of hash characters plus a space.
- Levels two through six use the secondary heading style by default.

A heading close resets its style, emits a newline, and schedules a blank separator.

### 12.3 Thematic breaks

A thematic break is rendered as sixteen horizontal box-drawing characters in a dim style, followed by normal block separation.

### 12.4 Block quotes

Every displayed line inside a block quote begins with a styled vertical box-drawing bar and a space for each active quote depth. Prefix styling is reset before body content, after which active body styles are restored.

The prefix must appear before text, before a span that begins a line, on blank quoted lines, and on code/HTML lines. A newline arms the next prefix rather than emitting it immediately.

Closing a quote completes any pending empty quoted line, emits a newline, schedules outer separation, and then decrements quote depth.

### 12.5 Admonitions

An admonition is recognized from a blockquote whose first content line is a bracketed exclamation tag naming one of: note, tip, important, warning, or caution. The tag line is structural and is not rendered as ordinary body text.

At entry, the renderer emits a lowercase bracketed type label on its own line using a type-specific color. The body uses a colored quote bar. Unknown future types may use a fallback admonition style. Closing follows blockquote-like spacing.

### 12.6 Lists

Unordered items use a Unicode bullet followed by a space. Ordered items use the current sequential number, a period, and a space. Markers are dim by default.

Each nested list level indents markers by two spaces relative to its parent. Entering a nested list begins it on a new line. Leaving the outermost list schedules separation before the next major block.

Checked task items use a bracketed check mark; unchecked items use an empty bracket pair. The task marker replaces the ordinary bullet or number text, although ordered-list sequencing state still belongs to the list.

An item close ensures the next item begins on a new line. Loose-list paragraphs receive visible blank separation; tight-list paragraphs do not.

### 12.7 Code blocks

If a fenced block has a language word, that word is displayed in a subdued language-label style on a line before the code. Unknown and absent language words still allow plain code rendering.

Recognized languages enable lightweight incremental syntax highlighting. The scanner is intentionally language-agnostic after the language gate and assigns five token classes: normal, keyword, punctuation, string/regular-expression, and comment. Multiline strings and comments persist across input chunks. Whitespace is left unstyled.

The recognized language words, compared case-insensitively, are: bash, c, c#, c++, cc, clj, cljs, cpp, cs, csharp, css, cxx, dart, elixir, erl, erlang, ex, exs, f#, fish, fsharp, go, golang, groovy, haskell, hs, htm, html, java, javascript, js, jsx, json, julia, kotlin, ksh, kt, kts, lua, matlab, ml, nim, objc, objective-c, ocaml, perl, php, pl, ps1, powershell, pwsh, py, python, r, rb, rs, ruby, rust, scala, sh, shell, sql, swift, toml, ts, tsx, typescript, vb, vbnet, xml, yaml, yml, zig, and zsh.

At block close the highlighter must flush held lookahead and its final token. An empty code block emits an open-box placeholder followed by a space so the block remains visible. A nonempty block preserves code bytes after indentation and fence removal.

### 12.8 HTML blocks

HTML block content is scanned once and presented as follows:

- comments are hidden completely;
- CDATA markers are removed and CDATA content is shown verbatim;
- processing instructions and declarations are shown verbatim;
- valid known entities are decoded;
- recognized presentation tags apply the same terminal behavior as their Markdown equivalents;
- unknown tags remain visible verbatim;
- text remains literal, with no Markdown interpretation.

Construct state must carry across HTML text callbacks so split terminators do not leak comment contents or markers.

### 12.9 Footnotes and references

When the footnote section opens, the renderer emits a blank line, a secondary-style `Footnotes` heading, and a newline. Each definition begins with its raw label in brackets and a trailing space using footnote style, followed by its body parsed as inline content across the retained definition lines. Definitions are separated by newlines. The section closes with a newline.

When the reference section opens, the renderer emits a blank line, a secondary-style `References` heading, and a newline. Each retained definition is rendered in source-like form: bracketed label, colon, destination, optional quoted title, and newline. The section uses the link-URL style.

Reference-definition text is accumulated by line so that, when OSC 8 is enabled, only the visible destination can be wrapped in a hyperlink. Unusually long lines may fall back to bounded raw streaming rather than unbounded accumulation.

## 13. Span presentation

### 13.1 Emphasis family

Emphasis applies italic, strong applies bold, and strikethrough applies strikeout. Nested combinations are recomposed after every reset so none of the outer attributes is lost.

### 13.2 Inline code and highlight

Inline code uses a contrasting foreground and background. Highlight uses reverse video by default. Both are isolated styles and must survive nested emphasis and surrounding styles.

### 13.3 Links

Link labels use a prominent underlined link style.

With OSC 8 enabled and a nonempty destination, the visible label is enclosed in an OSC 8 hyperlink and no visible destination suffix is added. Bytes capable of terminating or reshaping the OSC sequence, including controls and delimiter bytes, must be percent-encoded in the metadata destination.

With OSC 8 disabled, the label is followed by a space and the destination in parentheses using a subdued URL style.

### 13.4 Images

A Markdown image is presented textually, beginning with `[IMG: ` followed by its styled alt content.

With OSC 8 enabled, the alt content links to the image source and the construct ends with `]`. With OSC 8 disabled, the source is shown in parentheses; a nonempty title follows as a quoted value inside the same suffix.

An inline HTML image shows its alt text and uses its source as the hyperlink or visible parenthesized suffix. It does not add the Markdown image label unless that label is present in the source representation.

### 13.5 Footnote references

A footnote reference is rendered immediately as its raw label in brackets using the subdued footnote style. There is no body content inside the span callbacks.

### 13.6 Unresolved reference hints

An unresolved reference link renders its styled visible label followed by a subdued `ref:[label]` annotation. It is not made clickable, even if a matching definition is encountered later.

An unresolved reference image begins with `[IMG: `, renders its styled alt content, then adds a subdued parenthesized `ref:[label]` annotation before closing.

### 13.7 Inline HTML spans

Recognized inline HTML tags map to the corresponding terminal behavior:

- bold, italic, strikethrough, code, and keyboard tags open and close styles;
- anchor tags capture and decode `href`, then behave like Markdown links;
- break tags emit a terminal newline and re-arm quote prefixes;
- image tags render alt text and source behavior;
- unsupported tags are output verbatim.

## 14. Table presentation

### 14.1 General shape

Tables use Unicode box-drawing borders with one space of horizontal padding on each side of cell content. The output has:

- a top border;
- one or more rendered header lines;
- a header/body separator;
- body row lines as they arrive;
- a bottom border at table close.

Header content is bold by default. Border content is dim. Inline styles and hyperlinks inside cells are preserved.

### 14.2 Measuring cells

Column sizing uses terminal display columns, not byte counts or Unicode scalar counts. Measurement must ignore SGR and OSC sequences.

The width model must handle at least:

- ordinary characters as one column;
- combining marks and format controls as zero columns;
- CJK and other wide characters as two columns;
- common emoji grapheme clusters, including variation selectors, modifiers, regional-indicator flags, keycaps, tag sequences, and zero-width-joiner families, as a single two-column display cluster.

For each column, retain:

- natural width: widest observed cell plus two padding columns;
- minimum preferred width: longest run without a preferred wrap point plus padding, never less than three;
- rendered width: width used by the currently visible table;
- alignment from the delimiter row.

### 14.3 Width limiting

If no terminal width is supplied, columns use their natural widths. If the natural table exceeds a usable terminal width, available content width is distributed among columns while respecting, when possible, each column's minimum preferred width and natural-width cap.

The complete table width includes all column widths and the vertical borders. If the terminal is too narrow even for minimal cells, the renderer may leave natural widths rather than produce invalid geometry.

### 14.4 Wrapping

Cell content wraps to rendered content width, which is the column width minus two padding columns. Preferred breaks occur at breakable whitespace, useful path/URL punctuation, and between adjacent wide characters. Forced newlines create forced slices. Leading and trailing breakable whitespace at wrap boundaries is omitted.

If no preferred break fits, content may break at the next display cluster to guarantee progress. A display cluster must never be split.

Every wrapped slice must be ANSI-self-contained. A continuation slice reapplies active style sequences from the preceding slice; a non-final slice closes styles with a reset. OSC hyperlinks must remain syntactically valid across wrapping.

Alignment is applied independently to every wrapped slice:

- default and left alignment place all spare space on the right;
- right alignment places it on the left;
- center alignment divides it, with any odd remainder on the right.

A physical table row is as tall as its cell with the most wrapped slices. Shorter cells contribute blank padded slices.

### 14.5 Streaming redraw

The header is drawn as soon as the table head closes. Each body row is measured when it closes.

If a new row does not alter rendered widths, only that row is appended. If it changes widths, the renderer moves the cursor up by the number of terminal lines occupied by the current table, returns to the line start, clears to the end of the display, and redraws the stored header and every body row at the new widths.

To prevent pathological oscillation or excessive repaint cost, implementations may cap the number of full repaints. After the cap, later width-changing rows may be appended using the last rendered widths. The reference behavior permits up to fifty full repaints per table.

All table-owned rows and cells remain available until the bottom border is emitted. Table close releases them and schedules normal inter-block spacing.

## 15. Default theme semantics

The default theme should provide these semantic distinctions without requiring a particular numeric color palette:

| Element | Default semantic style |
|---|---|
| Level-one heading | bold, high-contrast foreground and background |
| Other headings | bold blue |
| Bold / italic / strike | corresponding terminal attributes |
| Inline code | warm foreground on dark background |
| Code language | dim italic accent |
| Highlighted keyword/string/comment | distinct keyword, string, and dim-comment colors |
| Thematic break, list markers, quote bars, table borders | dim |
| Table header | bold |
| Link label | bold, underlined, bright blue |
| URL and footnote | subdued blue |
| Image label | bold purple accent |
| Highlight span | reverse video |
| Admonition types | distinct cyan, green, purple, yellow, and red accents |

Themes consist conceptually of an opening sequence and a closing sequence for every styled element. Empty styles are valid. Rendering correctness must not depend on every theme slot being nonempty.

## 16. Streaming compromises and non-retroactivity

The following behavior is normative for this streaming profile:

| Feature requiring future input | Streaming decision |
|---|---|
| Reference link resolution | emit a labeled unresolved hint immediately; emit definitions later |
| Footnote validation | emit every syntactic reference immediately; emit every first definition later |
| Tight versus loose first list item | initially render as tight; add separation later if needed |
| Multiline Setext heading | only the final held line becomes the heading |
| Table widths | repaint the active table when later rows widen it |

No other ordinary content may be repainted or revised. In particular, a later definition must not transform an already-visible reference hint into a clickable inline link.

## 17. Memory and latency requirements

The formatter must begin producing useful output before end of input whenever a stable line or paragraph prefix exists.

Memory for ordinary prose should be proportional to the current unresolved region, not the total bytes already processed. The following inputs may legitimately grow memory:

- a single unterminated line;
- a paragraph beginning with unresolved reference-like syntax;
- a paragraph containing an unmatched backtick run or other cross-line opener;
- accumulated link and footnote definitions;
- a table, because prior rows are required for repaint;
- a single very large output line or table cell, subject to output-spool and cell-buffer policies.

Output should be emitted at complete rendered-line latency where possible. Fenced code and HTML blocks should emit each finalized source line. Plain paragraphs should normally lag by one line, except where ambiguity requires a larger retained window.

## 18. Safety and robustness

### 18.1 Terminal control safety

Markdown text is terminal output, so raw control characters other than handled line endings and nulls may still affect a terminal. Integrations handling untrusted input should optionally sanitize source controls. At minimum, generated OSC 8 metadata must sanitize control and OSC-delimiter bytes so a destination cannot terminate the generated sequence.

Style resets must be emitted at safe boundaries and the command-line adapter should emit a final reset even after successful rendering.

### 18.2 Limits

Implementations should impose defensive limits on deeply nested block and isolated-style stacks, integer growth, destination/title capture, and line accumulation. Hitting a hard allocation or arithmetic limit must fail safely rather than wrap an index or size.

Truncating stored hyperlink, image, or HTML attribute metadata is acceptable when the visible label remains intact and generated terminal sequences remain well formed. Definition and source text must otherwise not be silently dropped.

### 18.3 Unicode robustness

Invalid UTF-8 must not cause out-of-bounds reads or infinite loops. A malformed byte may be treated as a one-column unit for table measurement and passed through unchanged. Valid combining and emoji sequences must be kept intact during cell wrapping.

## 19. Acceptance criteria

An independent implementation conforms when it satisfies all of the following:

### 19.1 Parser behavior

- Core CommonMark examples parse according to their block and inline meanings, subject only to the documented streaming compromises.
- Active extensions recognize tables, strikethrough, task lists, permissive autolinks, footnotes, admonitions, and highlights.
- Event output is invariant under single-write, line-sized, fixed-size, and byte-sized input chunking.
- Empty input opens and closes only the document structurally.
- A trailing unterminated line is rendered during close.
- CRLF split across writes is one line ending.
- Paragraph text streams before close when safe and is never duplicated after buffer reclamation.
- Cross-line emphasis, strong emphasis, links, and code spans resolve without leaking their delimiters.
- An unclosed code span remains held until paragraph close, then renders literally.
- A single-line Setext heading is never first emitted as a paragraph.
- Fenced code and HTML content emit line by line.
- Indented-code trailing blanks are omitted while interior blanks are preserved.
- Table conversion and subsequent ordinary paragraphs remain correct after buffer reclamation.
- Duplicate normalized definitions retain the first definition.

### 19.2 Streaming-specific behavior

- Reference links and images emit unresolved hint spans even without definitions.
- Inline links and images are not mistaken for unresolved references.
- Link definitions render in a final References section in definition order.
- Every syntactic footnote reference renders immediately, including orphans.
- Every retained first footnote definition renders in a final Footnotes section, including unreferenced definitions.
- Later loose-list evidence produces the necessary visible separator without rewriting an earlier item.
- Multiline Setext behavior follows the final-line-only compromise.

### 19.3 Renderer behavior

- Nested styles survive inner resets and close in a visually correct state.
- Pending blank lines flush before early streamed text and before an early span opener.
- Every line in nested quotes, code blocks, HTML blocks, and admonitions receives the correct prefix.
- OSC 8 links are well formed and sanitized; disabling OSC 8 exposes destinations visibly.
- Entities decode consistently in body text and attributes, while unknown entities remain visible.
- HTML block comments stay hidden across callback boundaries.
- Supported fenced languages highlight incrementally without changing code content; unsupported languages remain plain.
- Empty code blocks remain visibly represented.
- Tables preserve inline styling, alignment, Unicode widths, wrapping, and valid box geometry.
- A table can redraw after a wider later row without disturbing output outside that table.
- The final partial rendered line is delivered even without a terminal newline.

## 20. Implementation handoff summary

The essential design is a line-driven block parser feeding a SAX-like event renderer. Complete code and HTML lines are final immediately. Paragraphs use a movable commit frontier: emit the safe prefix, retain anything a future line can reinterpret, and delay the paragraph's own enter event until its type is certain. The renderer is intentionally tolerant of that ordering and triggers spacing and quote prefixes from text or span entry as well as block entry.

Definitions are removed from their source positions and emitted at close. References and footnotes do not delay live output for future resolution. Tables parse row by row but retain rendered cell content so their active region can be repainted when widths grow. Every subsystem that spans callbacks—paragraph delimiters, CRLF, syntax tokens, HTML constructs, styles, and output lines—carries explicit state, making arbitrary input chunking semantically invisible.
