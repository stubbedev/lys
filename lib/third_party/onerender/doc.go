// Package onerender lays out and paints HTML and CSS without a browser: a
// styled tree (from a parsed document or built with Go calls) becomes boxes,
// fragments, a retained display list, pages and hit-test answers, and from
// there pixels, paginated documents or accessibility facts. It runs no
// scripts and fetches nothing: the host passes the clock, the input events and
// every resource.
//
// The engine is retained and incremental. A [Page] keeps its box and fragment
// trees between frames, restyles and lays out only what a change reached, and
// patches transforms and opacities in the display list without laying out at
// all. Layout, hit testing and painting follow CSS 2.2 and the modules named
// in the property docs, with browsers' behaviour where the specifications
// leave a choice. Output is deterministic: the same document, viewport, fonts
// and time give the same geometry, display list and pixels on every platform.
//
// The packages:
//
//   - onerender (this package): style, layout, paint, events, forms, hit
//     testing, animations, paged media. The low level.
//   - [recursiveai.org/go/onerender/render]: HTML and CSS to an image, a PNG
//     file, paginated images or a tagged PDF in one call, with the default
//     fonts.
//   - [recursiveai.org/go/onerender/pdf]: writes display lists and paged
//     documents as tagged PDF; the low level under render.PDF.
//   - [recursiveai.org/go/onerender/raster]: draws a display list into pixels.
//   - [recursiveai.org/go/onerender/accessibility]: the facts of a laid-out
//     page that an accessibility checker reads.
//   - [recursiveai.org/go/onerender/defaultfonts] and the font modules under
//     fonts/ (noto, cjk, emoji): font data, imported for its side effect.
//
// # Quick start
//
// Six tasks cover most uses; each has a runnable Example in the package that
// owns it.
//
// 1. HTML to a PNG file. The render package is the happy path (render.PNG,
// render.HTML and render.Pages); see ExamplePNG in that package.
//
//	err := render.PNG(w, html, css, render.Options{Width: 800, Height: 600})
//
// 2. A page in a frame loop. Load a document into a [Page], feed it the clock
// ([Page.SetTime], [Page.Advance]) and input ([Page.Pointer], [Page.KeyDown],
// [Page.Wheel]), look at the [Change] each call returns, and paint or patch
// only when it says to. A [RetainedList] diffs frames and collects the damage,
// and raster.DrawRegion redraws just that. See ExamplePage_frameLoop.
//
//	page := onerender.NewPage(onerender.Options{Width: 1280, Height: 720})
//	err := page.LoadDocument(doc)
//	...
//	change := page.Pointer(onerender.PointerInput{Action: onerender.PointerMove, X: x, Y: y})
//
// 3. Paginate for print. [Page.Paginate] fragments the same layout into pages
// ([PagedDocument]); [PagedDocument.PaintPage] paints one. See
// ExamplePage_Paginate and render.Pages.
//
// 4. Accessibility facts. accessibility.FromPage reads boxes, text, paint
// order and the colour behind text off a laid-out page. See its ExampleFromPage.
//
// 5. HTML to a tagged PDF. render.PDF (or render.PDFBytes) paginates the
// document with its print style sheets and writes the file; the pdf package's
// Writer takes display lists and paged documents of your own. See ExamplePDF in
// package render.
//
//	res, err := render.PDF(w, html, css, render.Options{}, render.PDFOptions{})
//
// 6. Build a UI without HTML. A [Builder] makes a tree of nodes with CSS
// [Declaration]s, controls and states, and flushes edits incrementally into a
// page. See ExampleBuilder.
//
// # Three ways to fill a page
//
// A [Page] gets its content from one of three routes; use one per page.
//
//   - A parsed document: [Page.LoadDocument], then [Page.Update] with the
//     change set of every edit. The cascade comes from onehtml.
//   - A [Tree] of styled nodes ([Page.Tree]): set [Style] values directly and
//     call [Page.Layout]. No cascade, no user-agent sheet.
//   - A [Builder] ([NewBuilder]): a friendlier route to a Tree, with CSS
//     declarations. Its page belongs to it: [Page.LoadDocument] and
//     [Page.Update] return [ErrOwned].
//
// The zero Page, Builder and Tree are not usable; make them with [NewPage],
// [NewBuilder] and the page's [Page.Tree]. The zero [DisplayList] is an empty
// list ready to use.
//
// # The Page, by area
//
//	Loading and size   LoadDocument Update Tree Resize SetViewport Viewport DevicePixelRatio
//	                   NodeOf DOMNode Tag
//	Layout             Layout LayoutContext LayoutCount Root Paginate PaginateContext
//	Geometry           Rects BoundingClientRect TextRects TextBoxes ElementMetrics ScrollMetrics
//	                   ControlPart ResolvedValue
//	Hit testing        ElementFromPoint ElementsFromPoint HitTest CursorAt CaretFromPoint
//	Painting           Paint PaintContext PatchAnimations HostImage ImagePixels ImageSVG
//	Clock, animation   SetTime Time Advance Animating Frame NextCaretBlinkTime
//	Pointer and keys   Pointer KeyDown KeyUp Wheel SetInputOptions SetDoubleClick Activate
//	State queries      Hovered Active Focused FocusVisible Focusable Disabled State Validity Fraction
//	Focus              Focus Blur TabOrder
//	Events             AddEventListener RemoveEventListener HasListeners DispatchEvent SetEventObserver
//	Scrolling          ScrollTo ScrollBy ScrollIntoView ScrollOffset SetScroll ScrollGeneration
//	Selection          Selection SetSelection SelectAll SelectNodeContents SelectedText SelectionRects
//	                   ClearSelection SetSelectionRange
//	Editing            InsertText Undo Redo Copy Cut Paste SetClipboard CaretRect CaretVisible
//	Composition (IME)  CompositionStart CompositionUpdate CompositionCommit Composition Composing CompositionRect
//	Control values     SetValue SetChecked SetIndeterminate SetSelectedIndex SelectPopup
//	Diagnostics        Diagnostics DiagnosticReport
//
// Every call that can change what shows returns a [Change]: [ChangeNone],
// [ChangePatch], [ChangeRepaint] or [ChangeRelayout], each including the ones
// before it, so a host loop does the least work that is right. Geometry and
// hit queries lay the page out first when it is dirty, as the CSSOM View
// queries do; [Page.Layout] stays for a host that wants the cost at a moment
// of its choosing.
//
// # Units and conventions
//
//	Lengths, positions, rects   CSS px, float64. Queries answer in the space of
//	                            getBoundingClientRect: the viewport, at the current
//	                            scroll offsets. Pointer input is in viewport px.
//	Display lists               CSS px in root space; the rasterizer scales by the
//	                            device pixel ratio and snaps nothing.
//	Device pixels               image sizes and raster regions; raster.Options.Size
//	                            gives ceil(css px * device pixel ratio).
//	Time                        milliseconds, float64, like DOMHighResTimeStamp:
//	                            SetTime, Advance, Event.Time, NextCaretBlinkTime.
//	                            The one exception is Event.ElapsedTime, in seconds
//	                            as the DOM has it. The library never reads a clock.
//	Colours                     [Color]: sRGB, straight alpha, components 0 to 1; it
//	                            is an image/color.Color. Pixels are straight-alpha
//	                            image.NRGBA.
//	Matrices                    [Matrix] is [a b c d e f] (CSS matrix(), SVG, canvas)
//	                            and [Matrix3D] lists sixteen numbers as CSS matrix3d()
//	                            does; both compose with Mul, where m.Mul(n) applies n
//	                            first.
//	Text indices                [AnalyzeBidi] and [LineBreakOpportunities] count code
//	                            points (runes), not bytes. Selection and caret
//	                            offsets are UTF-16 code units like the DOM's.
//	Node handles                [NodeID] indexes a [Tree]; 0 is [NoNode].
//
// # Painting properties
//
// The parsed painting values live in [Style.Paint] ([PaintStyle]): [BgLayer]
// and [BgImage] (backgrounds), [GradientSpec] and [StopSpec], [ShadowSpec],
// [OutlineSpec], [DecorationSpec], [ClipShape], [MaskLayerSpec] and
// [BorderImageSpec]. They are exported because a Go-built tree sets them
// directly; the painter and tests are their only readers, and fields are added
// over time.
//
// # Writing modes
//
// writing-mode (horizontal-tb, vertical-rl, vertical-lr, sideways-rl and
// sideways-lr), text-orientation and text-combine-upright follow CSS Writing
// Modes 4. The principal mode of the root element sets the mode of the initial
// containing block, whose inline size is then the viewport's height. A box
// whose mode runs along other axes than its container's is laid out in its own
// logical frame and placed as a box of the size that layout comes to; geometry
// queries, hit testing, scroll offsets and the display list all answer in
// physical coordinates, so a host never maps axes itself. Upright characters
// take the vertical advances and the vert and vrt2 forms of their font, and
// text-combine-upright sets a run in one upright cell of one em, compressed to
// fit. Form controls, margin boxes (which take the root's mode, or their own)
// and text-overflow follow the mode too. [WritingMode] and [TextOrientation]
// give the computed values; see ExamplePage_verticalWriting.
//
// # Paged media and fragmentation
//
// [Page.Paginate] is the way to paged output. The fragmentation engine under
// it ([CollectBreaks], [Fragmenter], [Cut], [BreakPoint], [ApplyCuts]) is public
// for hosts that cut a layout themselves (columns, print previews, custom
// page shapes); most programs never touch it.
//
// # Other modules' types in this API
//
// The API includes types of onehtml (the document, nodes and change sets that
// [Page.LoadDocument], [Page.Update] and [Page.DOMNode] take and return) and
// of onefont (the parsed face of a [FontFace], and [LoadFont]'s result). Their
// major versions move together with this module's. [LoadFont] stays as the way
// to check a font file without adding it to a [Fonts].
//
// # Fonts
//
// Text shapes through onefont with the faces of a [Fonts]. [Options].Fonts nil
// means every font package the program linked ([NewRegisteredFonts]; the
// default Liberation, Carlito and Caladea families come with the render
// package or a blank import of defaultfonts), and an empty set notes one
// [DiagMissingGlyph] diagnostic that names the missing package. The registry is
// process-wide: link font packages from the main program, and let a library
// build its set with [NewFonts].
//
// # Concurrency
//
// A [Page], [Builder], [Tree], [DisplayList], [RetainedList] and [Fonts] being
// filled are not safe for concurrent use; one goroutine owns each. A [Fonts]
// that is complete is read-only and may be shared by many pages. Reading a
// display list from many goroutines is safe while nothing writes it, which is
// what the rasterizer relies on. The font registry functions are safe for
// concurrent use. Listeners and the [Options] callbacks run on the goroutine
// that made the call.
//
// # Hostile input
//
// HTML, CSS, fonts, images and options are untrusted. No input makes a public
// function panic, and none makes the work grow without a bound; what a limit
// cuts off is reported, never silent. There are four outcomes:
//
//   - the page keeps what fits and notes a [DiagLimitExceeded] diagnostic
//     ([Page.DiagnosticReport]); nothing is returned as an error;
//   - the operation returns an error matching [ErrLimit] (every limit error
//     of the module's packages matches this one value, whichever package
//     returned it);
//   - a value outside its range is replaced by the nearest one in range
//     ([NewPage], [Page.Resize], [Page.SetViewport]), or refused with an error
//     matching [ErrInvalidArgument] by [CheckViewport];
//   - a [context.Context] ends a long operation with the context's error
//     ([Page.LayoutContext], [Page.PaintContext], [Page.PaginateContext]).
//
// The diagnostic list keeps [MaxDiagnostics] (256) entries and counts the
// rest.
//
// Limits a host can set ([Options].Limits; zero takes the default, a value
// above the ceiling is lowered to it; [DefaultLimits] returns them all):
//
//	MaxBoxDepth    512        deeper boxes are laid out empty, with a diagnostic
//	MaxBoxes       2,000,000  one container's rebuild stops generating boxes
//	MaxLines       100,000    a block container stops laying out lines
//	MaxTextBytes   8 MiB      an inline formatting context drops further text
//	MaxFloats      4096       floats beyond it no longer avoid each other
//	MaxTreeNodes   2,000,000  [Tree] constructors return [NoNode]
//	MaxTreeDepth   1,048,576  a deeper child is left detached
//	MaxTreeText    32 MiB     a text node past the total is refused
//	MaxLayoutWork  100M       the pass lays out the rest empty, with a diagnostic
//	Fonts          32 MiB     [FontLimits]: input 32 MiB, decoded 64 MiB, 256 tables
//
// Fixed limits:
//
//	viewport side            at most [MaxViewport] (1e9 CSS px)
//	device pixel ratio       [MinDevicePixelRatio] 0.01 to [MaxDevicePixelRatio] 64
//	pages                    [PagedOptions].MaxPages, at most 100,000; the rest of
//	                         the content stays on the last page and the document
//	                         is [PagedDocument.Truncated]
//	grid tracks per axis     10,000; items and lines past it are clamped
//	font catalog             [MaxFontFaces] (4096) faces; registering more is refused
//
// Display list (each refused add returns [ErrLimit] and leaves the list as
// it was; painting a page notes the cut as a diagnostic):
//
//	items 1,048,576 ([ListMaxItems])        open scopes 256 ([ListMaxScopeDepth])
//	verbs per path 1,048,576            verbs per list 8,388,608
//	glyphs 4,194,304                    source text 8,388,608
//	stops per gradient 1,024            gradients 262,144
//	faces 4,096                         strings 1,048,576
//	filter operations 32                blur radius 4,096 px
//	mask layers 16                      coordinates finite, within +-1e9
//
// The rasterizer (package raster) refuses a surface past 16,384 px a side or
// 64 Mpixels, and layers past its layer budget, with an error matching
// [ErrLimit] (raster.ErrLimit is the same value).
package onerender
