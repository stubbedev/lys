# gonum's dsp/fourier

- **Upstream:** gonum.org/v1/gonum v0.17.0: `doc.go`, `fourier.go` and `internal/fftpack` of
  `dsp/fourier`
- **Licence:** BSD 3-Clause (`LICENSE`)
- **Used by:** `cava`, for the audio visualiser

## Differences from upstream

- Only the real forward transform is carried.
- Products are rounded before they are added, for the same coefficients on every
  architecture.
- The twiddle tables come from `gomath`.
