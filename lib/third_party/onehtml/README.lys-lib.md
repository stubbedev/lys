# recursiveai.org/go/onehtml

- **Upstream:** recursiveai.org/go/onehtml v1.6.0: the root package, `css` and the
  `internal` packages they import, without tests or generators
- **Licence:** MIT or Apache-2.0 (`LICENSE-MIT`, `LICENSE-APACHE`); its tables' data under
  the terms in `THIRD-PARTY-NOTICES.md`
- **Used by:** `third_party/onerender`, for parsing HTML and CSS and computing styles

## Differences from upstream

- Float products are rounded before they are added, and `math`'s inexact functions come
  from `gomath`.
- `Styles.WithInteraction` restyles only the elements a hover, press or focus change can
  reach.
- Styles allocate less: one length context per style, and initial values parsed once.
- Table and rule attributes of old mail work: `background`, `bordercolor`, `color` and
  `noshade`.
- Quirks mode takes lengths without a unit and hex colours without `#`, for the
  properties the Quirks Mode Standard lists.
- `clip` takes a zero without a unit in every mode.
- `align` on `div`, `p` and table parts moves tables as well as text.
- `border-image` sets its longhands; an invalid one is ignored whole.
- `frame`, `border` and `rules` draw table borders as browsers do.
- `ComputedStyle.IsCurrentColor` tells a border without a colour from one in the text's.
