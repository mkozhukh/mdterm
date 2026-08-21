# Highlighted code

Go, with a comment, a string, and keywords:

```go
// Handler serves one request.
func Handler(w http.ResponseWriter, r *http.Request) error {
	name := r.URL.Query().Get("name")
	if name == "" {
		return fmt.Errorf("missing %q", "name")
	}
	/* a block comment
	   that runs over lines */
	return nil
}
```

Python, where `#` opens a comment:

```python
def greet(name=None):
    """A docstring
    over two lines."""
    if name is None:  # nothing to do
        return
    print(f'hello {name}')
```

JavaScript, with a template literal spanning lines:

```js
const message = `line one
line two`;
export default function run(xs) {
  return xs.filter((x) => x != null).map(String);
}
```

An unsupported language stays plain:

```brainfuck
+[----->+++<]>+.---.
```

An indented block is never highlighted:

    plain text, four spaces in
