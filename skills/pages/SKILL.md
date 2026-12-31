---
name: pages
description: "Use before writing an HTML page for a person to look at (an artifact): a report, a comparison, a chart, a mockup of a screen, a small app. How to lay it out so it reads well on a phone and a desktop, in light and dark, and what the page may load."
---

# pages

A page is there to be quicker to read than the same words in the chat.

## 1 · Decide, before the first tag

1. **Who opens it, and what must they know after five seconds?** That sentence is the `h1`, with its number in it when
   there is one ("Not ready: 4 tests to fix first", not "Test report"). The next lines give the reason. When they have
   to choose, say which one you would take, answer what they lean to, and say what would change it. A mockup is the
   exception: its `h1` is the screen's own.
2. **What shape does the content have?** Pick the form from it:

| The content | The form |
|---|---|
| the same facts about several things | one table; the things being chosen between are its columns |
| a change over time | lines, or stacked bars when the total is the point |
| amounts to rank | bars in a table, longest first |
| one to three numbers | a sentence |
| things to do or fix | a list, in the order to do them, each with its evidence |
| a screen | the screen itself, filling the window, with controls that respond and believable sample values in every field |

3. **What can go?** Say each fact once. Everything the person gave you that bears on the question stays; a tile, a
   summary or an intro that repeats it goes.

## 2 · Start from the closest example

Read the one that fits, whole, and reuse how it is built (the colour tokens, the phone rules, the chart code):
`examples/report.html`, `examples/comparison.html`, `examples/chart.html`, `examples/mockup.html`.

An example is a skeleton, not a look: two pages from this skill should not be taken for one another. **Before the CSS,
write the look in one line, as a comment in the `<head>`**: the ground, the strong colour and why it suits the
subject, the type, how dense, how the width is used. For example `<!-- look: tide table; cold white, deep green for
high water, monospace figures, dense, two columns on a desktop -->`. Then replace every colour value of the example.
- **Existing look first**: a page about a product that has colours and type of its own uses those.
- **Type**: system fonts only: `system-ui` for work and screens, `ui-serif, Georgia, serif` for something to read
  slowly, `ui-monospace, Menlo, Consolas, monospace` for code and ids. Text 16 or 17 px, never under 13; two or three
  sizes above it.
- **Colour**: greys with a slight tint, and one strong colour for the thing the page is about. A second meaning
  (failed, passed) gets its own colour and always a word with it.
- **Grouping**: a heading and space, thin lines between rows. A box is for an object of its own, never inside a box.
- Leave out what marks a page as generated: gradients, emoji, small capitals above headings, a coloured bar down the
  left of a box, a pill on every row, numbers nobody gave you.

## 3 · Light, dark, phone

- `:root { color-scheme: light dark; --ink: light-dark(#1b2126, #e6e9eb); }`: every colour is a token with both
  values. Dark is chosen, not inverted: a near-black ground and lighter, calmer accents. Text needs 4.5:1 on its own
  background, grey text and text on a coloured button too.
- `<meta name="viewport" content="width=device-width, initial-scale=1">`, and at 390 px nothing scrolls sideways. What
  breaks it is a table of five or more columns or a row of tabs: on a phone hide the columns that explain least, or
  stack each row as the comparison example does; put more than four sections in a `select`. A grid or flex child that
  holds text needs `min-width: 0`.
- An SVG with a `viewBox` shrinks its text with it. Draw at the measured width, as the chart example does.
- At 1440 px, text lines stay under 70 characters while tables, charts and screens use the width.
- Buttons and fields are at least 40 px high, and native (`button`, `input`, `select`, `details`).

## 4 · What a page may load

It runs in a sandbox with an address of its own. Best is one file that needs nothing.
- Scripts, styles, fonts, images and media load from `https:` or from the artifact's own folder. `fetch` reaches that
  folder only, so put the data in the page.
- `localStorage`, `sessionStorage` and cookies throw an error that stops the script. Forms do not submit: handle the
  button. `iframe` and `base` are blocked. A link to another site needs `target="_blank"`.
- Write `<script type="module">`: in a plain script a `const` called `top` is an error, and nothing runs.

## 5 · Before you publish

Go through your file once and fix what fails: the `h1` says the answer; every number, count and "new" or "first" is in
what you were given or follows from it (count again, row by row); nothing says how a thing works that nobody told you;
each table fits in 358 px; no colour, heading or section of the example is left. With a browser at hand, look at 390
and 1440 px in light and dark. Then publish: the tool `artifact`, or `smithy artifact add <file.html>`. Tell
the person what you made up, if anything.
