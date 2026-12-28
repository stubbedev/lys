# Allocation and syscall baseline

What the hot paths cost, how the numbers are measured, and the
allocation budgets the test suite enforces. The budgets are hard
ceilings: a regression past one fails `just check`.

## Method

Machine: Intel i5-10400F (6 cores, 12 threads), Go 1.27, Linux, measured
2026-11-01 at load 3-20. Each benchmark runs six times; the tables give
the median. The canvas and text benchmarks live with their code in
lys-lib.

    go test -run '^$' -bench . -benchmem -count 6 ./widget ./app
    go test -run TestAllocBudget -v ./app ./widget

`just bench` runs every benchmark once; CI archives that output for
trend watching and does not gate on it, since shared runners are too
noisy for timing. Allocation counts are deterministic, so the budget
tests gate those instead.

A change to a hot path is measured with benchstat over six runs
before and after, and leaves the goldens byte-identical
(`git diff -- '*testdata/golden*'` empty).

## Widget gallery

`buildShowcase` is the lys-ui-hello window shape: 75 widgets. The style
benchmarks load a 25-rule stylesheet over the same tree.
`settingsTree` is a settings window at 1605x1391.

| benchmark | sec/op | B/op | allocs/op |
|---|---|---|---|
| ShowcaseMeasure (settled tree) | 31ns | 0 | 0 |
| StaticTreeMeasure (warm, cache hits) | 30ns | 0 | 0 |
| ShowcaseArrange (settled tree) | 6.6ns | 0 | 0 |
| ShowcasePaint (full frame: measure+arrange+damage+paint) | 353µs | 162 | 1 |
| ProgressOnlyFrame (one bar animating, damage-clipped) | 33.7µs | 32 | 1 |
| AutosizedListFrame (settled 200-row list, nothing changed) | 69ns | 0 | 0 |
| EntryPaint (steady entry repaint) | 49.6µs | 3 | 0 |
| SettingsFrame/layout (settled tree) | 66ns | 0 | 0 |
| SettingsFrame/paint (whole window) | 1.71ms | 0 | 0 |
| SettingsFrame/sweep (a new width each frame) | 2.04ms | 101Ki | 12 |
| SettingsFrame/resize (two widths in turn) | 2.13ms | 101Ki | 12 |
| StyleGalleryFullRestyle (match+compute, whole tree) | 271µs | 0 | 0 |
| StyleGalleryClassToggle (single restyle) | 2.4µs | 0 | 0 |
| StyleGalleryPaint (styled steady frame) | 260µs | 129 | 1 |

A frame costs what it changes. A box no invalidation reached since its
last arrange returns from Arrange at once, the damage walk skips a branch
with no mark, and a label outside the damage skips its paint. SettingsFrame's
101Ki is the harness collecting damage into a fresh rect list; a window
reuses its buffer.

## Input events

Per event, over the gallery. A gesture delivers tens of events per
frame, so each allocation here would multiply.

| benchmark | sec/op | B/op | allocs/op |
|---|---|---|---|
| PointerMove (hover hit walk) | 274ns | 0 | 0 |
| WheelOverScroll (one wheel tick into a scrolled list) | 250ns | 0 | 0 |
| DragHover (drag-hover walk) | 250ns | 0 | 0 |

A hit walks the ancestors' `clip-path`s, since a clipped-out region
takes no pointer events.

## Icon lookup

72 names over a desktop-sized search path, as a settings page asks.

| benchmark | sec/op | B/op | allocs/op |
|---|---|---|---|
| Lookup72/cold/scale1 (index built) | 1.67ms | 899Ki | 6300 |
| Lookup72/warm/scale1 | 7.6µs | 1344 | 36 |
| FirstNamespacedLookup/chain (one name, index built) | 12.6ms | 865Ki | 5844 |
| FirstNamespacedLookup/namespace (one name, `SetIconNamespace`) | 318µs | 9.6Ki | 122 |

## App loop

| benchmark | sec/op | B/op | allocs/op |
|---|---|---|---|
| ProgressOnlyFrames (real `hostWindow` draw, fake wire) | 12.0µs | 342 | 0 |

The idle tick over a wired window allocates nothing
(`app.TestAllocBudgetIdleLoopTick`), and an idle loop schedules no
wakeup at all (`app.TestIdleLoopDoesNotWake` pins zero wakeups across
a 200ms idle window).

## Startup

From exec to the first committed frame, on private headless sway at load
4, median of 12. lys-ui-columns draws no themed icon; lys-ui-hello does.

| client | time |
|---|---|
| lys-ui-columns | 22ms |
| lys-ui-hello | 59ms |
| lys-ui-settings | 31ms |

The default look draws in the embedded Geist, so it scans no font
directory. The first system family or uncovered rune builds the font
store: 12-14ms with about 470 fonts and a warm index. The first themed
icon lists the theme's directories: 11.3ms, 6028 syscalls, on a desktop
whose theme chain declares 1323 of them.

## Steady-state syscalls

Measured with the compositor in the loop, in a private test environment
only (`just test-env <dir>`, its own `XDG_RUNTIME_DIR` and socket,
never the desktop session). Each demo runs under `strace -f -ttt`, and
its entries are counted over 5s after 3s of settling, resume lines
excluded. Per demo: `bench/data/syscalls-by-window.txt`.

A client with no timer armed is at zero: no syscalls and no context
switches, lys-ui-multi over a 10s window once its spare buffers are
trimmed, 5s after the last frame. Every syscall count above zero in that
file is the demo's own timer or animation.

A timer wake sends nothing: `Session.WakeAfter` sets the socket's read
deadline, so the compositor does not hear of it. lys-ui-gallery's spinner
costs 1.2-1.6% of a core at 60 frames a second, about 13 syscalls a frame
under strace, 8 allocations.

## Settings window frames

The real lys-settings window, drawn headless by its frame driver
(settings/internal/settings/framecost_test.go) as a window draws it:
layout, damage drain, moves copied, owed regions painted. Same machine,
measured 2026-11-28, median of the scenario's frames (a cross-fade is
11 frames at 120 Hz):

    LYS_FRAMECOST=1 go test -run TestFrameCostReport -v ./settings/internal/settings
    LYS_TEST_GPU=lavapipe ...                       # adds the Vulkan rows

CPU renderer, before #471 and after:

| frame | 2880x1800 at 1.5 | 1920x1080 |
|---|---|---|
| launcher wheel step | 61.0 ms, 4.49 Mpx, 7,524 allocs -> 4.9 ms, 0.47 Mpx, 39 | 37.2 ms, 1.80 Mpx -> 3.0 ms, 0.19 Mpx |
| launcher touchpad step (7.3 px) | 76.4 ms, 4.49 Mpx -> 3.6 ms, 64 kpx | 46.6 ms -> 15.1 ms (#474), 26 kpx |
| cross-fade frame | 113-165 ms, 8,473 allocs -> 55-56 ms, 1 | 59-61 ms -> 22-23 ms |
| switch, first frame | 151-167 ms -> 133-154 ms | 77-138 ms -> 65-80 ms |

On the GPU path a cross-fade frame now records 3 ops (1,342 before)
and a touchpad step 16. A switch's first frame is the page build and its
first layout (#473). `TestScrollAndSwitchFramesDoBoundedWork` gates the
pixels, ops and allocations; the times are not gated.

Measured again on 2026-12-04 on an Intel Core Ultra 7 258V (Lunar Lake),
a laptop-class integrated GPU, at load 10-16, the same report run on the
CPU renderer and twice more with `LYS_TEST_GPU`: its own Vulkan device
and lavapipe. Median of the scenario's frames; a fresh build's first
frame is one frame. A Vulkan frame's CPU time is its recording and
submission, and "a frame" after it is the same with its wait for the
GPU:

| frame | renderer | 2880x1800 at 1.5 | 1920x1080 |
|---|---|---|---|
| launcher wheel step | CPU | 1.9-2.7 ms, 0.44 Mpx, 18-21 allocs | 0.8-1.5 ms, 0.18 Mpx, 21 |
| | Vulkan, host GPU | 1.7 ms CPU, 93 ops, 16 allocs | 1.3 ms, 87 ops, 17 |
| | Vulkan, lavapipe | 0.9-1.0 ms CPU, 7.0 ms a frame | 1.2 ms CPU, 5.6 ms a frame |
| launcher touchpad step (7.3 px) | CPU | 1.1-1.7 ms, 55 kpx, 1 alloc | 0.5-1.3 ms, 22 kpx |
| | Vulkan, host GPU | 1.3 ms CPU, 16 ops | 0.8 ms, 17 ops |
| | Vulkan, lavapipe | 0.7-1.3 ms CPU, 3.9 ms a frame | 0.9 ms CPU, 1.8 ms a frame |
| cross-fade frame | CPU | 4.6-11.2 ms, 1.93-1.96 Mpx, 1-283 allocs | 2.1-4.2 ms, 0.83 Mpx |
| | Vulkan, host GPU | 0.4-0.9 ms CPU, 3 ops, 0.6-8.6 ms a frame | 0.2-4.1 ms CPU, 3 ops, 0.7-4.1 ms a frame |
| | Vulkan, lavapipe | 0.4-1.2 ms CPU, 38-68 ms a frame | 0.4-3.1 ms CPU, 23-47 ms a frame |
| switch, first frame, page kept | CPU | 31-42 ms, 4.49 Mpx, 20-41 allocs | 11-18 ms |
| | Vulkan, host GPU | 13-32 ms CPU, 567-738 ops | 3.6-4.7 ms CPU, 470-638 ops |
| | Vulkan, lavapipe | 1.8-1.9 ms CPU, 1.9-21.7 ms a frame | 1.4-2.8 ms CPU, 2.8-15.5 ms a frame |
| switch, first frame, page built ahead | CPU | 27-33 ms, 4.49 Mpx, 233 allocs | 11-14 ms, 196-200 allocs |
| | Vulkan, host GPU | 14.1 ms CPU, 508 ops, 217 allocs | 16.4 ms CPU, 481 ops |
| | Vulkan, lavapipe | 2.0 ms CPU, 34.3 ms a frame | 2.8 ms CPU, 2.8 ms a frame |
| switch, first frame, fresh build | CPU | 33-90 ms, 4.9k-17.7k allocs | 14-71 ms, 4.8k-17.2k allocs |
| | Vulkan, host GPU | 11.4-50.4 ms CPU, 728-1,699 ops, 4.8k-17.5k allocs | 8.8-27.2 ms, 630-1,382 ops |
| | Vulkan, lavapipe | 7.8-35.4 ms CPU, 11-115 ms a frame | 8.2-85.6 ms CPU, 8.5-85.7 ms a frame |

A scroll step and a cross-fade meet the 8.3 ms frame at 120 Hz on the
CPU renderer and on the host GPU; on lavapipe the cross-fade's wait for
llvmpipe is 38-68 ms, which is what #579 tracks. A switch's first frame
meets it on no renderer here: 13-32 ms to a page the window kept, 14.1
ms to one built ahead and 11.4-50.4 ms to a fresh build on the host GPU,
and 27-42 ms on the CPU renderer, which paints the whole 4.49 Mpx window
in that frame either way. What a fresh build adds on top is the page it
builds (#577).

A page the window does not keep is built across the frames that show it
(#577): the sections its first view meets are built, styled and arranged
in the frame that picks the page, and the sections past it land as the
page's lazy columns reach them, a view a frame, so nothing above the view
moves and the extent settles as they land. The first-frame gate of
`framecost_test.go` holds that in counted work: the widgets the first
frame builds over the page's, and the widgets it styles and arranges.

Measured again on the same Lunar Lake, at load 2-4, the fresh switches
the report makes to each of `reportPages` at both sizes. Each is one
frame, its own CPU time (layout, record, submit), beside the counted
work the same switch does:

| renderer | size | fresh switch first frame |
|---|---|---|
| CPU | 2880x1800 at 1.5 | layout 2.5-5.8 ms, paint 25-52 ms the whole page, 30-58 ms CPU, 4.8k-17.7k allocs |
| | 1920x1080 | layout 2.6-5.9 ms, paint 10-19 ms, 15-23 ms CPU, 4.6k-17.2k allocs |
| Vulkan, host GPU | 2880x1800 at 1.5 | layout 2.6-7.5 ms, record 0.4-1.3 ms, 5.4-8.7 ms CPU (16.2 ms and 18.7 ms on two pages whose submission the loaded machine held), 728-1,699 ops, 4.8k-17.5k allocs |
| | 1920x1080 | layout 2.6-4.9 ms, record 0.3-1.1 ms, 4.2-7.2 ms CPU, 630-1,382 ops |

The layout is the frame: on the host GPU it is 60-85% of the fresh
frame's CPU, the record and submission the rest, and the paint is the
same whole page a kept page paints. Within the layout, a CPU profile of
the fresh switches (`-cpuprofile` of `TestFrameCostReport`, labels on
the switch frames) reduces to:

| function | share of the first frame |
|---|---|
| `widget.measureOuter` (the measure pass over the view) | 71% |
| the arrange pass (`Box.Arrange` on down) | 33% |
| `node.style` - the first cascade of each widget the view meets | 30% |
| `ownVisible`, which reads that style | 30% |
| `node.restyle`, mostly `matchClassOf` and `style.Scratch.Revalidate` | 24% |
| the GPU record and its submission (`cgocall`) | 26% |
| `Label.wrapped` and shaping the view's text | 5% |

The shares overlap: the style is inside the measure that first reads it.
No single function is hot. The cascade shares its computed styles (38
cascades against 253 restyles for a fresh wm-binds), the page's shared
column widths are read 0-3 times in the first frame, and the waste is
what the first frame *builds*: motion builds 1668 of its 1968 widgets in
the first frame to arrange 155, the rows of its collapsed sections, which
no layout of that frame reaches (see the Budgets table).

Measured again on the same Lunar Lake (Intel Core Ultra 7 258V, its Arc
140V through Mesa's ANV, `VK_DRIVER_FILES` at the host's
`intel_icd.x86_64.json`), after 83d2d614f, which builds a folded
section's rows when it opens, and after a row's arrange stopped asking
its children for widths at its own height. Other work kept the machine
at load 5-8, and each figure is the one frame the report draws for it,
so a submission held by the loaded GPU shows as one page's outlier:

| renderer | size | fresh switch first frame | quick click to a page not built ahead |
|---|---|---|---|
| CPU | 2880x1800 at 1.5 | layout 2.5-5.0 ms, 31-51 ms CPU, 4.2k-13.5k allocs | layout 1.7-5.4 ms, 36-48 ms CPU |
| | 1920x1080 | layout 2.1-4.9 ms, 16-20 ms CPU | layout 1.4-5.9 ms, 16-24 ms CPU |
| Vulkan, host GPU | 2880x1800 at 1.5 | layout 2.3-7.9 ms, record 0.4-1.7 ms, submit 1.1-7.4 ms, 5.2-13.4 ms CPU, 728-1,520 ops | layout 1.7-7.6 ms, submit 1.2-10.0 ms, 3.9-16.5 ms CPU |
| | 1920x1080 | layout 2.1-4.4 ms, record 0.3-0.7 ms, submit 0.6-4.8 ms, 3.4-8.8 ms CPU | layout 1.4-5.7 ms, 2.9-8.0 ms CPU |

On the host GPU at 1920x1080 every fresh switch and quick click but
one fits the 8.3 ms frame (bar's fresh switch, 8.8 ms, 4.8 ms of it
the submission). At 2880x1800 launcher, wm-pointer and launcher-modes
fit, at 5.2-8.0 ms, and bar, thresholds, motion, wm-keyboard,
wm-windows and wm-binds miss by 0.7-5.1 ms. What misses there is not
the build: a switch to a page the window kept, which lays out nothing,
takes 7.3 ms (submit 7.0 ms), and one to a page built ahead 11.2 ms
(submit 10.8 ms), the GPU taking the whole 4.49 Mpx window that frame.

Before the row change the quick clicks on motion and wm-windows at
2880x1800 measured nothing: their sidebar rows lay under the sidebar's
search, so the click landed on the search and no switch happened. The
report now reveals a row a click would not reach, and
`TestEveryReportSizePointsAtItsOwnLayout` clicks every report page at
both sizes and fails when one does not switch.

What the fresh switch's first frame does per widget is now about one
cascade, one arrange and two to three measures past the caches (the
width for no height, the height at its width, and a container's own
first measure). A row arranged at its measured height used to ask each
child for its width at that height, a key no cache held: 10-32% of the
first frame's measures. A row now splits at the widths its height was
measured from and asks at its height only when stretched or squeezed to
another (`widget.TestARowAtItsHeightAsksNoWidthAtIt` and its squeezed
and stretched counterpart). The measures past their caches in the
first frame, at the laptop size:

| page | before | after |
|---|---|---|
| bar | 1,088 | 974 |
| thresholds | 667 | 574 |
| motion | 334 | 292 |
| wm-pointer | 845 | 708 |
| wm-keyboard | 659 | 594 |
| wm-windows | 624 | 552 |
| launcher-modes | 901 | 778 |
| wm-binds | 1,553 | 1,052 |

The measures it saved were mostly cache-warm leaves, so the layout's
wall clock moved by little: the median of 20 fresh switches a page,
recorded renderer, the two builds back to back, was 2.5-4.8 ms before
and 2.3-4.9 ms after, each page within -10% to +3%. A CPU profile of
those switches (40 a page) puts the layout's time in the cascade of
the widgets the view meets (about half, `matchClassOf`, `Revalidate`
and `settleStyle` the largest parts), the text's wrap and shaping
(about a fifth, mostly `render.wrapLines` segmenting and shaping every
break opportunity even for a label at no width limit) and building the
places the view reaches (about a fifth). No function is hot, and the
work counts are at one cascade and one arrange a widget, so the next
cuts are the constant cost of those, not fewer of them.

Measured again on the same Lunar Lake (Arc 140V, Mesa ANV) for #665,
at load 3-8, the report run twice on the tree before and twice after,
with each frame's device memory allocations read from
`gpu.FrameStats.MemoryAllocations`. The submission that kept a switch
to a page the window kept at 7.0 ms of 7.3, and swung from 1 to 42 ms,
was one allocation. `Device.Render` timed by phase over six switches to
kept pages at 2880x1800:

| part of `Render` | before | after |
|---|---|---|
| the whole call | 2.6-25.7 ms | 0.19-0.60 ms |
| `vkAllocateMemory` of the incoming page's 2496x1800 layer surface (19.7 MB) | 1.4-25.2 ms | none |
| playing the List into primitives, without the allocation | 0.13-0.27 ms | 0.09-0.13 ms |
| recording the command buffer | 0.08-0.25 ms | 0.05-0.25 ms |
| `vkQueueSubmit` | 20-58 µs | 15-73 µs |
| fence waits, implicit sync | none: the GPU a frame behind, offscreen targets | none |

`widget.Stack` lets the layer of the page it does not show go at rest
and makes one for the page a switch brings in, and the device freed the
one surface and allocated the other. The swing is the driver's: on this
machine a 20 MB `vkAllocateMemory` took 0.5-30 ms and one of 64-260 KB
from 0.4 µs to 6 ms, as the kernel's state went. A freed kept layer's
surface now goes to a pool of its own, apart from the scratch layers'
so neither grows or drops the other's, which the next kept layer takes
within the 4x waste a kept surface may carry, and `Trim` empties
(`gpu.TestASwitchsLayerTakesTheSurfaceTheLastOneLeft`,
`gpu.TestKeptLayersLeaveTheScratchSurfacesAlone`). The first frames of
the same switches, both runs, submission and CPU, and the device
allocations of their frames:

| switch, first frame | size | before | after |
|---|---|---|---|
| to a page kept | 2880x1800 at 1.5 | submit 1.1-3.0 ms, 1.4-3.5 ms CPU, 1 allocation each | submit 0.16-0.31 ms, 0.58-1.06 ms CPU, none |
| | 1920x1080 | submit 1.4-12.8 ms, 1.8-13.4 ms CPU, 1 each | submit 0.14-0.28 ms, 0.54-0.74 ms CPU, none |
| fresh, to each of `reportPages` | 2880x1800 at 1.5 | submit 0.37-18.7 ms (median 1.75), 5.6-24.6 ms CPU, 2-4 each | submit 0.28-8.2 ms (median 0.52), 3.1-14.4 ms CPU, none but wm-windows' 2 |
| | 1920x1080 | submit 0.27-3.8 ms (median 0.88), 3.3-27.0 ms CPU, 2-3 each | submit 0.15-0.64 ms (median 0.31), 2.6-8.5 ms CPU, none but wm-windows' 1 |
| quick click to a page not built ahead | 2880x1800 at 1.5 | submit 1.1-19.2 ms (median 1.70), 3.6-26.3 ms CPU, 2 each | submit 0.32-0.65 ms (median 0.37), 2.5-7.2 ms CPU, none |
| | 1920x1080 | submit 0.64-1.18 ms, 3.2-6.8 ms CPU, 2 each | submit 0.27-0.63 ms, 2.6-8.5 ms CPU, none |
| key pick to a neighbour | 2880x1800 at 1.5 | submit 0.10-41.5 ms (median 1.21), 32 of 36 allocating | submit 0.12-28.1 ms (median 0.28), 2 of 36 |
| to a page built ahead | 2880x1800 at 1.5 | submit 2.8-26.8 ms, 3 | submit 4.3-27.1 ms, 2 |

At 2880x1800 the fresh switches over the 8.3 ms frame went from 5 and 3
of 9 to 2 and 3, and the quick clicks from 6 and 2 to none; what misses
now is the layout (thresholds, wm-binds) and wm-windows' first show.
The allocations left are of what a frame shows for the first time: an
image's texture (wm-windows' first, each image its own
`vkAllocateMemory`), a segment's staging grown past its 64 KiB for
146-238 KB of path and box-shadow masks (shrunk again after eight
smaller segments), and the first frame two overlapping full-window
scratch layers meet (osd built ahead, the key pick to notifications),
whose second 20-22 MB surface is the 4-28 ms those frames still
submit in. An app trims an idle device (`bufferTrimInterval`), the
pool with it, so the first switch after a window sat idle allocates
its page's surface again.

Measured again on the same Lunar Lake for #577, at load 1, on the host
GPU, the report run three times on the tree before and three after,
interleaved, each run pinned with `taskset` to the four Lion Cove
P-cores (0-3) or to the four Skymont LP E-cores (4-7). The spread of
the unpinned runs was the core a frame ran on, not the collector: with
`GOGC=off` a page's fresh switches still spread 3.3-5.7 ms. An LP
E-core takes 1.6-1.8x a P-core's time for the same frame. Median of
the three runs, its range, CPU of the switch's first frame:

| switch, first frame | cores | size | before | after |
|---|---|---|---|---|
| fresh, to each of `reportPages` | P | 2880x1800 at 1.5 | 3.6-5.8 ms (one wm-windows frame at 18.4) | 3.6-5.4 ms |
| | | 1920x1080 | 3.2-5.6 ms | 3.2-4.8 ms |
| | LP E | 2880x1800 at 1.5 | 6.0-9.2 ms, 10 of 27 frames over 8.3 | 5.7-8.4 ms, 6 of 27 over |
| | | 1920x1080 | 5.0-8.5 ms, 6 over | 5.1-8.2 ms, 1 over |
| quick click to a page not built ahead | P | 2880x1800 at 1.5 | 2.8-6.4 ms | 3.0-5.8 ms |
| | LP E | 2880x1800 at 1.5 | 4.6-9.9 ms, 12 over | 4.8-8.9 ms, 11 over |
| | | 1920x1080 | 4.3-8.9 ms, 12 over | 4.3-8.7 ms, 4 over |

On a P-core every page's first frame of a fresh switch and of a quick
click fits the 8.3 ms frame at both sizes, with 2.9 ms to spare at the
worst; what misses is a frame the scheduler runs on an LP E-core: at
2880x1800 thresholds and wm-binds at 8.4 ms, and the quick clicks to
bar, launcher, thresholds and wm-binds at 8.6-8.9 ms.

What the fresh switch did twice: a widget a measure reached before its
container linked it was styled under no ancestors, then styled again
once linked. A size group's member measures its peers (the form
column's labels and controls of a row not yet linked), an item column
its peers' slots, a choice its segments before its box links them, the
bar preview's scaler its whole bar. A page's place (`pagePlace`) and
`widget.Deferred` now link what they build under them
(`widget.LinkBelow`) before anything measures it, and a widget no
layout has read and no style computed settles no ink, so a revealer
shown as it is built reads no style. The empty search of a card list
read every card's search text, which for wm-binds names each bind's
action from the schema; an empty filter now reads none. Per page, the
fresh switch's first frame (`osd -> page`, laptop size):

| page | styled | styled again | measured past caches | allocations (host GPU) |
|---|---|---|---|---|
| bar | 468 -> 372 | 111 -> 13 | 974 -> 796 | 5.8k -> 5.1k |
| thresholds | 294 -> 207 | 88 -> 1 | 574 -> 517 | 5.8k -> 5.5k |
| wm-pointer | 353 -> 291 | 63 -> 1 | 708 -> 622 | 4.5k -> 4.4k |
| wm-windows | 252 -> 242 | 26 -> 4 | 552 -> 510 | 4.9k -> 4.7k |
| wm-keyboard | 253 -> 236 | 23 -> 6 | 594 -> 584 | 4.9k -> 4.8k |
| wm-binds | 513 | 1 | 1,052 | 13.4k -> 10.5k |

What is left, measured, in order of size:

- **A dropdown's row icons** were the largest: a closed dropdown sized
  its face from every row's icon, so thresholds' 15 colour dropdowns
  built 630 row swatches in the first frame (the page's own count is
  342 widgets), 31% of that frame in a CPU profile. Rows now name their
  icon's shape (`widget.NewDropdownIcon`), and the face builds and
  measures one icon of each shape, the selection's own, building
  another row's only when the selection moves to it; the list builds
  every row's when it opens. thresholds' first frame, CPU renderer at
  2880x1800 on P-cores, two runs each: layout 4.1-4.6 ms to 2.2-2.7 ms,
  5.5k allocations to 4.5k, 1.8 MB to 1.1 MB.
  `TestAClosedDropdownBuildsOneIconOfEachShape` counts the builds.
- **Styled twice outside these packages.** The bar preview's buttons
  measure their labels as `barview` builds them (10 of bar's 13), and
  `launcherview.List.Arrange` measures its rows before linking them
  (about 50 widgets of the launcher page). Each place's own box is
  styled at its construction and again once linked (1-6 a page).
- **Linking every child as a box adds it** was tried and measured: it
  styles thresholds' peers once too, but wm-windows styled 75 more
  widgets and arranged 46 more, and wrapped boxes (`fieldRow`) relink
  under their wrapper and restyle, so it was reverted.
- **The first switch to a page in a new window** costs more than the
  report's, which visited the page before: bar's takes 8.4 ms and 7.6k
  allocations (median of 6, host GPU, unpinned) against 5.3 ms and 5.8k
  for its later fresh switches in one window, the 1.8k more mostly
  shaping its text (850) and its first cascades (790).
- **A one-pass layout** is not what is left: on a P-core the layout of
  the heaviest page is 3.5-4.1 ms, and the frames over 8.3 ms on an LP
  E-core missed by 0.1-0.6 ms before the dropdown icons were cut.

Measured again for #577 on an AMD Radeon RX 9070 desktop (12 threads,
Vulkan) on 2026-12-19, while other work held the machine at load 14-100,
so wall clock there is the scheduler's more than the frame's and the
counts are what to read. A CPU profile of the fresh switches' first
frames (`osd -> page`, laptop size, 30 a page) put about 10% of the layout in
wrapping labels, which shaped every candidate row of a line anew (a
prefix of the line per break opportunity, each a string and a cache
key), about 4% in interning a style the match class had already interned,
and, on wm-binds, 1.0k of 10.4k allocations naming every bind a chord
might clash with each time a list refreshed. What changed:

- A wrap shapes each hard line once and measures a candidate row by the
  advances of its runes in that shape; a line that fits its first row
  whole is that row, never segmented
  (`render.TestAFiniteWrapShapesEachHardLineOnce`).
- A restyle that takes its match class's kept style keeps that interned
  pointer instead of hashing the style into the table again.
- The ink and expansion setters leave a widget's rare state unallocated
  for the zero values (`widget.TestAPlainWidgetKeepsNoRareState` now
  lays its tree out).
- A bind card builds its clash row on its first clash, a list finds its
  clashes when a built card asks, a clash names the other bind only when
  it shows, read-only readers of lys-wm's values skip the copy, and an
  action already collapsed is compared as written.

The first frame of each fresh switch, the recorded renderer at
2880x1800, median of 15 a page, the tree before and after run twice
each, interleaved, at load 25-40:

| page | allocations | layout, before (two runs) | layout, after (two runs) |
|---|---|---|---|
| wm-binds | 10,305 -> 7,396 | 12.5, 9.9 ms | 10.4, 11.0 ms |
| bar | 6,468 -> 4,740 | 13.2, 10.9 ms | 9.1, 10.2 ms |
| launcher-modes | 6,408 -> 4,414 | 11.3, 8.9 ms | 8.0, 7.0 ms |
| launcher | 5,139 -> 3,715 | 8.4, 7.9 ms | 6.8, 7.2 ms |
| wm-windows | 4,876 -> 3,190 | 9.2, 7.7 ms | 5.5, 5.6 ms |
| wm-pointer | 4,663 -> 3,633 | 7.5, 6.6 ms | 5.2, 6.1 ms |
| thresholds | 4,500 -> 4,077 | 5.8, 5.7 ms | 5.5, 5.3 ms |
| wm-keyboard | 3,265 -> 2,262 | 6.0, 5.1 ms | 4.6, 4.8 ms |
| motion | 3,754 -> 1,764 | 6.5, 5.4 ms | 3.1, 3.2 ms |

wm-binds builds 800 widgets in that frame instead of 920 and stands at
1,577 settled instead of 1,845. Its layout did not move with its
allocations: its first view is about thirty bind cards, 511 widgets
styled and arranged, and what is left is the per-widget cascade and
measure the earlier profiles found flat.

Measured again for #577 on the same RX 9070 desktop, the report at load
3.5-4.8. What the first view built was more than the view:

- A lazy column's reach was moved only by the lazy columns above it, so
  a list nested under plain columns (a card group under its title, a
  section's rows under its header) reached a view further down than its
  scroll shows. A column now moves the reach to where each child
  starts, lazy or not (`widget.TestANestedLazyColumnReachesTheViewFromTheScrollsTop`).
- wm-binds' bind cards sit in one group per mode, whose list was not
  lazy, so the first group built every card it held, down to 1.8k px on
  a 1.2k px view. A group's list now holds back like the list around it.
- The first switch to a lys-wm page in a window normalised the defaults
  of the keys its rows compared, a YAML round trip of each, 3.0k
  allocations for wm-binds' bind list. The window normalises every
  default as lys-wm's config opens, off the loop
  (`settings.TestTheFirstSwitchToAWMPageAllocatesForItsView`).
- Each restyle cleared the whole chain of style adapters its work keeps,
  used or not: 3% of a fresh switch's layout. It stops at the first one
  the compute did not use.

wm-binds' first frame builds 564 widgets instead of 800 and styles and
arranges 327 instead of 511, 16 of its 61 binds; wm-windows styles 225
instead of 234 and the launcher 226 instead of 296. The recorded
renderer at 2880x1800, fresh switches in one window: wm-binds' layout
5.6-6.0 ms to 4.4-4.7 ms with the reach and the groups (10 a run), and
its median of 60 4.5 ms to 4.2 ms with the adapters, bar's 5.7 ms to
5.5 ms.

The report itself ran under `go test`'s collector setting, GOGC 100,
while lys-settings runs with `gcpolicy.Application`'s 400 and a 768 MiB
soft limit. Under 100 a collection overlapped most fresh frames of the
report's process, whose heap holds four windows, and its mark slowed
the layout 1.5-2x: wm-binds' first frame laid out in 8.5 ms in the
report and in 4.6 ms in a loop of the same switch. With `GOGC=off` the
report's layouts matched the loop's. The report now applies the app's
policy. Host GPU, first frame, total CPU, every page of `reportPages`:

| switch | 2880x1800 at 1.5 | 1920x1080 |
|---|---|---|
| fresh, from osd | 3.9-6.0 ms, bar 9.6 ms | 3.5-6.2 ms, bar 7.2 ms |
| quick click | 3.4-7.9 ms | 3.4-6.7 ms |
| launcher -> wm-binds, the first in the window | 7.2 ms | 7.0 ms |

Record and submit together are 0.9-2.0 ms of each, the whole window
painted for the cross-fade.

What misses is bar's fresh switch, and its layout (8.0 ms) is a cold
cascade rather than more work: it builds, styles and arranges what its
other switches do (410 styled), but 170 of its widgets find no match
class to share and cascade anew, 540 allocations and about 2 ms more.
A match class is keyed by its parent's class, and the parent's by its
state: resting the pointer on a sidebar row and moving it away left the
window's root, sidebar and stack `:hover`, so every class built under
them before missed. The same cost is the first switch to a page in a
new window (bar: 6.6k allocations and 7.7-8.2 ms of layout against 4.7k
and 5.5 ms). Sharing across an ancestor's state needs the key to drop
the state bits no selector reads on that ancestor; the cascade knows
the bits read on some ancestor (hover is among them, `button:hover >
image`), not on which ancestors, so that index is the next step.

The cascade now indexes, per state bit, the nodes some selector tests
it on, by the testing compound's id, class or element (a `:not()` or
`:is()` argument without one by the compound around it; `@scope`
bounds included), and a match class keys only the state bits some
selector tests on a node of its facts. The hovered root, sidebar and
stack keep their classes, so bar's fresh switch after a rest on a
sidebar row cascades nothing anew instead of 184 widgets, 4.75k
allocations instead of 5.3k
(`settings.TestAFreshSwitchAfterARestOnARowStylesAsOneWithout`). The
report at load 2.0-2.3, host GPU, first frame, total CPU:

| switch | 2880x1800 at 1.5 | 1920x1080 |
|---|---|---|
| fresh, from osd | 3.6-6.3 ms, bar 6.2-6.3 ms | 3.5-5.5 ms |
| quick click | 3.3-7.3 ms | 3.3-6.7 ms |
| launcher -> wm-binds, the first in the window | 6.9-7.2 ms | 6.7 ms |

Every switch the report draws fits 8.3 ms, key picks and search jumps
under 3.0 ms. The first switch to bar in a new window, which the
report does not draw, still misses: 10.0 ms at 2880x1800 (layout
7.6 ms, 6.7k allocations) and 9.1 ms at 1920x1080, as its tree's match
classes start empty.

The report now draws that case for every page of `reportPages`: a new
window presented on osd, lys-wm's config open, settled, then its first
switch. Two causes, both fixed:

- A new window's match classes start empty, so a page none of its
  pages shared classes with cascades anew (bar: 160 of its 410 styled
  widgets). lys-settings is one window a process, so sharing classes
  across windows would change no frame a user sees; the cascade itself
  has no hot function left to cut. Once presented and settled, the
  window warms every listed page it has not built, one page every
  25 ms of idle, built and laid out hidden with the next frame and
  dropped at the step after, none while a switch runs: about 3 s of
  idle steps for the 72 pages, each step a fresh switch's layout and
  no paint. Warming also shapes the pages' text.
- A match class kept its style keyed by the cascade snapshot, which a
  stylesheet attached or released anywhere rebuilds. The launcher
  preview attaches one and its release runs from a GC cleanup, so at
  GC-timed moments every tree's kept styles went stale and the next
  styles cascaded anew (wm-binds 60, launcher-modes 62 in one run).
  Installed sheets bump the style or variable generation, and attached
  ones key their subtree under the holder's own class, so the snapshot
  left the key (`widget.TestKeptStylesOutliveASheetAttachedElsewhere`).

Gates: `settings.TestTheFirstSwitchInANewWindowCascadesNothingAnew`
(no cascade and an allocation budget per page),
`TestASwitchBeforeTheWindowWarmedCascadesAnew`,
`TestAWindowWarmsEachPageOnceAndKeepsNone` and
`TestAWindowWarmsNoPageWhileASwitchRuns`. First switch in a new
window, host GPU (RX 9070), total CPU and allocations, two runs each
interleaved at load 2.4-3.7:

| page | 2880x1800 before | after | 1920x1080 before | after |
|---|---|---|---|---|
| bar | 9.7-9.9 ms, 6.8k | 7.1-7.3 ms, 4.9k | 10.2 ms, 5.6k | 5.8-6.1 ms, 4.0k |
| wm-binds | 7.6-7.9 ms, 10.4k | 5.5-5.9 ms, 6.2k | 6.8-6.9 ms, 10.1k | 5.2 ms, 5.9k |
| launcher-modes | 6.6-7.1 ms, 5.2k | 5.3 ms, 4.5k | 6.3-6.5 ms, 5.1k | 5.1-5.8 ms, 4.5k |
| launcher | 6.2-6.3 ms, 7.8k | 4.7 ms, 3.5k | 6.3-6.5 ms, 7.8k | 4.4-4.6 ms, 3.5k |
| thresholds | 5.4-5.5 ms, 4.8k | 4.4-4.8 ms, 4.3k | 5.3-5.5 ms, 4.8k | 4.6 ms, 4.3k |

Every first frame the report draws, at both sizes, is under 7.5 ms
(the heaviest a quick click to bar, 7.3-7.4 ms).

## Budgets

Each budget is the ceiling of 1.2x the measured count, and a change
that lowers a count tightens its budget in the same commit. They run
in `just check` through `go test`.

| budget | measured | ceiling | gate |
|---|---|---|---|
| gallery frame: measure+arrange+damage+paint | 1 (the harness's rect append) | 2 | `widget.TestAllocBudgetGalleryFrame` |
| whole-tree cascade rebuild | 0 | 0 | `widget.TestAllocBudgetStyleFullRestyle` |
| sibling-selector restyle of a wide sibling set | 0 | 0 | `widget.TestAllocBudgetSiblingRestyle` |
| a scroll step of a `TimeGrid`'s hours: arrange+damage+paint | 0 | 0 | `widget.TestAStepOfTheHoursAllocatesNothing` |
| a scroll step of a `MonthGrid`'s weeks: arrange+damage+paint | 0 | 0 | `widget.TestAStepOfTheWeeksAllocatesNothing` |
| a scroll step of an `AgendaList`: arrange+damage+paint | 0 | 0 | `widget.TestAStepOfAnAgendaAllocatesNothing` |
| times a month of 2000 events is read from its model, scrolled through and walked | 1 | 1 | `widget.TestAMonthOfTwoThousandEventsReadsTheModelOnce` |
| input-method composing display reads | 0 | 0 | `widget.TestAllocBudgetComposingDisplay` |
| Shape of a stable line (warm cache) | 0 | 0 | `render.TestAllocBudgetShape` |
| ShapeRunes of a stable rune slice | 0 | 0 | `render.TestAllocBudgetShapeRunes` |
| DrawAligned over a fixed box (warm) | 0 | 0 | `render.TestAllocBudgetDrawAligned` |
| canvas primitive mix repaint | 0 | 0 | `render.TestAllocBudgetCanvasPaint` |
| idle loop tick | 0 | 0 | `app.TestAllocBudgetIdleLoopTick` |
| key delivery through window and app hooks | 0 | 0 | `app.TestAllocBudgetKeyDelivery` |
| icon reap over many windows with no icons | 0 | 0 | `app.TestAllocBudgetIconReap` |
| file watch drain | 0 | 0 | `app.TestAllocBudgetFileWatchDrain` |
| damage walk under a visible toast | 0 | 0 | `app.TestAllocBudgetToastDamageWalk` |
| damage-restricted window frame | 0 | 0 | `app.TestAllocBudgetWindowFrame` |
| widgets arranged in the first steady frame | 172 | 207 | `widget.TestSteadyLayoutArrangesEachWidgetOnce` |
| widgets arranged once settled | 0 | 0 | `widget.TestASettledTreeArrangesNothing` |
| a fresh switch's first frame, per page: widgets built, styled, arranged, measured past their caches | the counts in `framecost_test.go` | 1.2x each | `settings.TestAFreshSwitchBuildsItsView` |
| widths a row arranged at its own height asks of its children at that height | 0 | 0 | `widget.TestARowAtItsHeightAsksNoWidthAtIt` |
| device memory allocations of a page switch's frame after the first, a scratch layer's first aside | 0 | 0 | `gpu.TestASwitchsLayerTakesTheSurfaceTheLastOneLeft` |
| a fresh switch's first frame, per page, the page shown once before: allocations | the counts in `framecost_test.go`, 1.8k-6.0k | 1.1x each | `settings.TestAFreshSwitchsFirstFrameAllocatesForItsView` |
| a fresh switch's first frame after a rest on a sidebar row against one without: cascades, allocations | 0 more, 4.75k against 4.75k | equal, 1.05x | `settings.TestAFreshSwitchAfterARestOnARowStylesAsOneWithout` |
| the first switch to wm-binds in a window, its glyphs never drawn: allocations | 11.2k | 1.1x | `settings.TestTheFirstSwitchToAWMPageAllocatesForItsView` |
| wm-binds' cards a fresh switch's first frame builds past the view and the card below it | 0 | 0 | `settings.TestTheFirstFrameOfATallSectionBuildsOnlyItsView` |
| rows a nested lazy column lays out past its scroll's view | 0 | 0 | `widget.TestANestedLazyColumnReachesTheViewFromTheScrollsTop` |
| shapes a finite wrap asks of its font, per hard line | 1 | 1 | `render.TestAFiniteWrapShapesEachHardLineOnce` |
| a fresh switch's first frame, per page: widgets styled a second time | the counts in `framecost_test.go`, 1-13 | held at the count | `settings.TestAFreshSwitchBuildsItsView` |
| widgets a deferred place's build styles a second time, a size group across it | 0 | 0 | `widget.TestADeferredPlaceStylesWhatItBuildsOnce` |
| styles a revealer shown before its first layout reads | 0 | 0 | `widget.TestARevealerShownBeforeItsFirstLayoutStylesNothingYet` |
| card texts an empty card filter reads | 0 | 0 | `settings.TestAnEmptyCardFilterReadsNoCardText` |

Two app gates count work instead of allocations:
`app.TestAllocBudgetPumpScopedDamageWalk` (a drained `Invoke` that
touched no tree runs no damage walk) and
`app.TestAllocBudgetTooltipPainterPass` (a settled tooltip runs no
paint pass, an owed frame exactly one).

The CSS engine has its own allocation-free gates:
`internal/style`'s `TestComputeVarFreeAllocatesNothing` and
`TestSelectorFormsAllocateNothingPerMatch` (the matcher and cascade),
`widget.TestEffectsFastPathAllocationFree` (a frame with no rendering
effect), and `widget.TestCSSLayoutSteadyFrameAllocatesNothing` and
`widget.TestCSSGridSteadyFrameAllocatesNothing` (static flex, flow and
grid trees).

## Known costs

Allocation and syscall sites the profiles show, each with its cost and
why it stays:

- **`widget.CollectDamage`'s rect list**: about one allocation per
  dirty frame when the caller keeps no buffer, as the benchmarks do. A
  window keeps its own `widget.DamageCollector`.
- **`render.NewScaled` per non-window canvas** (`app/dragdrop.go`,
  `app/print.go`): one Canvas per dropped-image paint and per printed
  page. That is event-time work; the frame path reuses the window's
  canvas (`Canvas.Reset`).
- **The Go runtime's background monitor**: nanosleep calls during tweens,
  inflated by strace, none at idle. It is not lys-ui code.
- **Walk snapshot buffers** (each `DamageCollector`'s kid stack, `styleStack`,
  `walkTreeStack`, the per-parent sibling lists) and **the rune-keyed
  shaping table**: the buffers are retained at the deepest tree the
  process has walked, plus one filtered child list per parent with
  sibling selectors (a few hundred bytes to a few KB for a 48-row
  list); the rune table is fixed-size (512 sets × 4 ways). They are
  never freed; the bound is the tree's shape.
