// Package css is the CSS side of onehtml that does not need a document: the
// CSS Syntax tokenizer and parser with exact source ranges, canonical
// serialization, and the conditions of conditional rules (media query lists
// and @supports).
//
// # Syntax
//
// [ParseStylesheet], [ParseBlockContents] and [ParseDeclarations] return a
// [Tree]: the tokens, the comments between them and the rules and declarations
// found in them. [ParseRule], [ParseDeclaration], [ParseValue] and
// [ParseValues] parse one item or a list of component values. Malformed CSS
// never fails: constructs the specification drops stay in the tree as
// [NodeInvalid] nodes, so every byte of the input belongs to some construct and
// a tree always re-serializes to its source ([Tree.Source]). The only errors
// are limits ([ErrLimit]), and the three outcomes of the single-item entry
// points ([ErrEmpty], [ErrInvalid], [ErrExtraInput]).
//
// All offsets are byte offsets into the UTF-8 source text. Nothing recurses on
// nesting depth: blocks deeper than [WithMaxNesting] stay unparsed and
// [Tree.NestingLimitReached] reports it.
//
// A stylesheet that arrives as bytes is decoded by onehtml.ParseStylesheet
// (byte order mark, Content-Type charset, @charset, UTF-8); its decoded text
// goes to [ParseStylesheet] when a syntax tree is wanted.
//
// # Conditions
//
// [ParseMediaQueries] parses a media query list, canonicalizes it and
// evaluates it against an [Environment]. [ParseSupports] does the same for the
// condition of an @supports rule, and [DeclarationSupported] asks whether a
// property accepts a value.
//
// The package is pure computation: it fetches nothing and runs nothing.
package css
