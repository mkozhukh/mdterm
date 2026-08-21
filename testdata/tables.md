# Tables

A plain table with alignment:

| Language | Released | Typing   |
|:---------|---------:|:--------:|
| Go       | 2009     | static   |
| Python   | 1991     | dynamic  |
| Rust     | 2010     | static   |

Cells keep their inline styling and their pipes:

| Construct | Example         | Note                     |
| --------- | --------------- | ------------------------ |
| bold      | **loud**        | survives the cell border |
| code      | `a | b`         | the pipe is content      |
| link      | [site](/where)  | stays clickable          |
| missing   |                 |

Wide characters and emoji count as two columns:

| Locale | Word     |
|--------|----------|
| ja     | 日本語     |
| emoji  | 👩‍👩‍👦 flag 🇯🇵 |

A table inside a quote:

> | key | value |
> |-----|-------|
> | one | 1     |

Rows that widen a column force the table to repaint:

| n | text |
|---|------|
| 1 | s |
| 2 | a somewhat longer cell |

Text after the table.
