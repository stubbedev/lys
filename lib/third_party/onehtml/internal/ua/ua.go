// Package ua holds the user agent style sheet of the HTML Standard, section
// "Rendering", as data. The text is generated; the Go files carry its source
// URL, date and checksum.
package ua

//go:generate go run ./gen -in rendering.html -out ua_gen.go

// Prose holds default rules the HTML Standard's rendering section states in
// prose instead of in a style sheet block: the page margin of the body
// element and the textarea box. They follow the sheet's
// blocks, in the same namespace. The text-align rules are what browsers
// compute for the elements that align their descendants: the -webkit- keywords
// also move block children, th is -internal-center, centred unless its parent
// aligns text otherwise, and table is -internal-table, which ends a -webkit-
// keyword.
const Prose = `body { margin: 8px; }

textarea { display: inline-block; }

center, caption { text-align: -webkit-center; }
th { text-align: -internal-center; }
table { text-align: -internal-table; }

/* Sizes, cursors and display browsers give form controls and meters that the
   rendering section leaves to the implementation. */
input:not([type=radio i], [type=checkbox i], [type=range i], [type=image i], [type=hidden i],
[type=color i], [type=file i], [type=reset i], [type=button i], [type=submit i]) {
  padding: 1px 2px;
  border-width: 2px;
  border-style: inset;
  cursor: text;
}

input:is([type=reset i], [type=button i], [type=submit i]), button {
  padding: 1px 6px;
  cursor: default;
}

textarea { font-family: monospace; resize: both; }

label { cursor: default; }

meter, progress { display: inline-block; }
`
