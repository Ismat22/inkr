---
title: front matter should be hidden
---

<p align="center">
  <img src="logo.png" alt="Project Logo" width="120">
</p>

<h1 align="center">Sample Project</h1>

<p align="center">
  <a href="https://ci.example.com"><img src="https://img.shields.io/badge/build-passing-green" alt="build passing"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="MIT"></a>
</p>

# Heading One

A paragraph with **bold**, *italic*, ***both***, ~~strike~~, `inline code`, a
[link](https://example.com), an autolink https://go.dev and an emoji :rocket:.
This sentence is deliberately long so that it has to wrap across several lines of the terminal output.  
That was a hard line break. Press <kbd>Ctrl</kbd>+<kbd>C</kbd> to quit.

## Installation

```bash
# install with go
go install github.com/example/sample@latest
echo "a very long line that goes on and on and on and should be wrapped by the renderer at the edge"
```

```go
package main

import "fmt"

func main() {
	fmt.Println("hello, world")
}
```

    indented code block
    second line

### Lists

- First item
- Second item with a longer description that will need to wrap onto the next line nicely
  - Nested item
    - Deeper item
- Third item

1. One
2. Two
3. Three

- [x] Done task
- [ ] Todo task

#### Quotes

> A plain quote that spans
> multiple lines.

> [!NOTE]
> Useful information that users should know.

> [!WARNING]
> Critical content demanding immediate attention.

##### Table

| Feature | Status | Notes |
|:--------|:------:|------:|
| Tables | ✅ | aligned columns |
| Wrapping | ✅ | long cells are wrapped when the table is wider than the terminal |
| Emoji 🎉 | ⚠️ | wide chars |

##### Diagram

```mermaid
flowchart LR
    A[Markdown] --> B{Mermaid?}
    B -->|Yes| C[Unicode Diagram]
    B -->|No| D[Code Panel]
```

##### Math & HTML

Inline math $\alpha^2 + \beta^2 = \gamma^2$ and H<sub>2</sub>O (price $5 to $10).

$$
\sum_{i=1}^{n} \frac{1}{i^2} = \frac{\pi^2}{6}
$$

<table>
  <thead>
    <tr><th>Element</th><th align="center">Support</th></tr>
  </thead>
  <tbody>
    <tr><td>HTML tables</td><td align="center"><b>Yes</b></td></tr>
    <tr><td>Badges &amp; Math</td><td align="center"><b>Yes</b></td></tr>
  </tbody>
</table>

---

<details>
<summary>Click to expand</summary>

Hidden content here.

</details>

Here is a footnote reference[^1].

[^1]: And here is the footnote.
