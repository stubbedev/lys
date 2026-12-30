# Go's math

The functions of `math` whose results depend on the architecture. These give the same bits
everywhere, and the linter requires them in place of `math`'s.

- **Upstream:** Go 1.27.3's `math`
- **Licence:** BSD 3-Clause (`LICENSE`)
- **Functions:** `Sin`, `Cos`, `Sincos`, `Tan`, `Atan`, `Atan2`, `Asin`, `Acos`, `Exp`,
  `Exp2`, `Log`, `Log2`, `Log10`, `Pow`, `Cbrt`, `Hypot`, `Erf`, `Erfc`

Use `math` for the rest: `Sqrt`, `Floor`, `Abs`, `Mod` and the others are exact.

## Differences from upstream

- The assembly versions are left out. `Exp`, `Pow` and `Erfc` can differ from `math` on
  amd64 in the last bits.
- Each product is rounded before it is added, so arm64 does not fuse the two.
