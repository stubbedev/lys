# LibRaw's camera data

Data about cameras, transcribed from LibRaw into Go. No LibRaw code is carried.

- **Upstream:** [LibRaw](https://github.com/LibRaw/LibRaw) 0.22.3, commit
  cf02d66eb5c19d4e46df7aee0582e47a4918509a
- **Licence:** CDDL 1.0 (`LICENSE`), chosen from LibRaw's LGPL 2.1 or CDDL 1.0. The terms
  are per file, and the source of these files stays available here.
- **Copyright:** (C) 2008-2025 LibRaw LLC. Most matrices come from Adobe DNG Converter.
- **Used by:** `desktop/imagedecode/confined`, for camera raw files

| File | Data | From |
| --- | --- | --- |
| `colordata.go` | Black and white levels and the XYZ-to-camera matrix of 808 cameras | `src/tables/colordata.cpp` |
| `crops.go` | The visible area of each camera's raw image, and its black level | `src/metadata/identify.cpp` |
| `models.go` | Olympus and Panasonic model aliases | `src/metadata/normalize_model.cpp` |

`Lookup`, `CropOf`, `OlympusCrop`, `PanasonicMarginOf`, `PentaxCropOf`, `FujiCropOf` and
`NormalizedModel` are lys's own.

## Differences from upstream

- Entries that LibRaw's default build leaves out (`USE_6BY9RPI`) or comments out are left
  out.
- `crops.go` and `models.go` are transcribed by hand, for the makers whose raw images lys
  reads.
- Cameras LibRaw tells apart by a Sony maker note id are listed by their EXIF model.

## Regenerating

`gen.go` writes `colordata.go` from a LibRaw checkout. For a newer version, pass its version
and commit, and update them here:

```sh
go run gen.go -colordata <LibRaw>/src/tables/colordata.cpp \
  -version 0.22.3 -commit cf02d66eb5c19d4e46df7aee0582e47a4918509a
```
