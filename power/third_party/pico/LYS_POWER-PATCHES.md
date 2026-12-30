# pico's face detector

- **Upstream:** [nenadmarkus/pico](https://github.com/nenadmarkus/pico) at 7d550c78
- **Licence:** MIT (`LICENSE`)
- **Used by:** the attention check, on one greyscale camera frame before the screen dims

| File | From |
| --- | --- |
| `facefinder` | `rnt/cascades/facefinder`, unchanged and embedded in the binary |
| `pico.go` | `run_cascade`, `find_objects`, `get_overlap` and `cluster_detections` of `rnt/picornt.c` |

The SHA-256 of `facefinder` is
`d8014993e7298c7b1865d1f8b855d6dbf4ec5c808bf879e2091ab6837abf90cd`.

## Differences from upstream

- The C is ported to Go.
- The window loop and the overlap test use integers, for the same result on every
  architecture.
- Rotated cascades and the detection memory across frames are left out.
- A cascade file that is too short or too long is an error.
