# mdterm

Streaming Markdown to styled terminal output, in Go.

Feed it Markdown as it arrives — one byte, one line, or a whole document per
write — and it emits terminal text as soon as each piece has a stable meaning.
Built for incremental producers like LLM responses, where waiting for the end of
the document isn't an option.

```bash
go get github.com/mkozhukh/mdterm
```

## Quick start

```go
s := mdterm.New(os.Stdout)
for chunk := range stream {
    s.Write([]byte(chunk))  // renders whatever is now unambiguous
}
s.Close()                   // finishes open blocks, emits deferred sections
```

`Session` is an `io.WriteCloser`, so `io.Copy(s, r)` works too. `Render` is the
one-shot form:

```go
mdterm.New(os.Stdout).Render("# Hello\n\nSome **bold** text.\n")
```

The same bytes give the same output no matter how they're split across writes. A
session isn't safe for concurrent use.

## Options

```go
s := mdterm.New(os.Stdout,
    mdterm.WithTheme(mdterm.DarkTheme),   // default: detected from the background
    mdterm.WithWidth(mdterm.TerminalWidth()), // default: no limit
    mdterm.WithHyperlinks(false),         // default: OSC 8 links enabled
)
```

- `WithTheme` picks the colour theme. Without it, the terminal background is
  queried once per process, falling back to `DarkTheme`.
- `WithWidth` sets the terminal width in display columns. Tables use it to
  decide column widths and wrapping. Zero or negative means no limit.
- `WithHyperlinks` toggles OSC 8 hyperlinks. On, link labels are clickable. Off,
  destinations are printed in parentheses.

## What it renders

CommonMark, plus the extensions this profile enables:

| Feature | Rendered as |
|---|---|
| Headings | level-one in reverse video, levels two and up prefixed with hashes |
| Emphasis, strong, strikethrough | the matching terminal attributes |
| Inline code, highlight (`==text==`) | contrasting colours, reverse video |
| Links, images, autolinks | OSC 8 hyperlinks, or a visible destination |
| Lists, task lists | bullets, sequential numbers, `[✓]` / `[ ]` |
| Block quotes | a vertical bar on every line, nested to depth |
| Admonitions (`> [!NOTE]`) | a coloured type label and a coloured bar |
| Fenced and indented code | a language label and incremental highlighting |
| Pipe tables | Unicode box drawing, alignment, wrapping, live redraw |
| Footnotes | references in place, definitions in a closing section |
| Reference links | a `ref:[label]` hint, definitions in a closing section |
| HTML | presentation tags interpreted, comments hidden, the rest verbatim |

## Streaming behaviour

Output is never retracted. Anything a later line could still reinterpret is held
back instead of shown and corrected:

- a paragraph's last line is held, so a Setext underline or a table delimiter
  row can retype it;
- an unmatched backtick run, an open delimiter, or an unfinished tag holds the
  frontier further back until it resolves;
- everything before the frontier is emitted right away, so long prose streams a
  line at a time.

Four things can't be decided from the past alone:

- **Reference links** render as `label ref:[label]` at once; the definitions
  appear in a *References* section at close. A later definition never turns an
  earlier hint into a link.
- **Footnotes** render every syntactic reference at once, and every retained
  first definition in a *Footnotes* section at close, referenced or not.
- **Loose lists** start tight. When a blank line proves the list loose, the
  separation is added before the next item instead of inserted retroactively.
- **Tables** are the one exception to no-retraction. A later row that widens a
  column repaints the table's own lines, and nothing else on screen.

Memory follows the unresolved region, not the document — a megabyte of prose
costs one held line. Definitions, an active table's rows, and a single very long
line are the things that legitimately grow.

## Themes

A `Theme` maps each semantic element to a `Style{On, Off}` pair of terminal
sequences. Both halves can be empty — nothing in the renderer depends on a slot
being filled — so a theme can style as much or as little as it likes.

```go
custom := mdterm.DarkTheme            // start from a built-in
custom.Name = "custom"
custom.Heading1 = mdterm.Style{On: mdterm.StyleBold + mdterm.ColorBrightRed, Off: mdterm.ColorReset}
custom.Link = mdterm.Style{On: mdterm.ColorBrightYellow, Off: mdterm.ColorReset}

s := mdterm.New(os.Stdout, mdterm.WithTheme(custom))
```

The slots:

| Group | Fields |
|---|---|
| Blocks | `Heading1`, `Heading`, `CodeBlock`, `CodeLang`, `Rule`, `Quote`, `ListMark` |
| Inline | `Bold`, `Italic`, `Strike`, `Code`, `Link`, `URL`, `Image`, `Highlight`, `Footnote` |
| Code tokens | `Keyword`, `String`, `Comment`, `Punct` |
| Tables | `TableBorder`, `TableHeader` |
| Admonitions | `Admonition`, keyed by type, with `note` as the fallback |

`DarkTheme`, `LightTheme`, and `PlainTheme` ship with the package. `PlainTheme`
fills no slot at all and renders structure without colour, which is what you
want for a pipe or a log file. `AutoDetectTheme` picks between dark and light by
querying the terminal background.

A terminal reset clears enclosing attributes as well, so the renderer reapplies
every still-active style after each `Off`. Nesting survives intact — code inside
a link, bold inside a highlight, emphasis in a table cell — whatever a theme
puts in each slot.

## CLI

```bash
go install github.com/mkozhukh/mdterm/cmd/mdterm@latest

mdterm < document.md                  # from a file
mdterm '# Title' 'Some **bold** text' # from arguments
mdterm -theme plain -width 80 < doc.md
mdterm -pace 40ms < doc.md            # watch it stream in
```

| Flag | Meaning |
|---|---|
| `-width` | terminal width in columns; `-1` detects it, `0` means no limit |
| `-theme` | `auto`, `dark`, `light`, or `plain` |
| `-links` | emit OSC 8 hyperlinks (default true) |
| `-pace` | pause between input chunks, to watch a document render incrementally |

The command always leaves the terminal with no attributes set, even after an
error.

## Notes

- Markdown text becomes terminal output, so control characters in untrusted
  input reach the terminal. Hyperlink metadata is percent-encoded, so a
  destination can never terminate the sequence it travels in. Source control
  bytes pass through — sanitize them upstream if the input is hostile.
- Invalid UTF-8 passes through unchanged and counts as one column wide.
- `spec.md` is the full behavioural specification. The section numbers in the
  source comments refer to it.

## License

MIT
