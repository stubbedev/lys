# LibRaw 0.22.3's camera data, as Go data

`colordata.go` is the table of `src/tables/colordata.cpp` (the one
`LibRaw::adobe_coeff` reads) of LibRaw 0.22.3, tag `0.22.3`, commit
cf02d66eb5c19d4e46df7aee0582e47a4918509a of
https://github.com/LibRaw/LibRaw: 808 cameras, each its maker, model
prefix, black and white level overrides, and XYZ-to-camera matrix.
Entries LibRaw's default build leaves out (`#ifdef USE_6BY9RPI`) and
entries LibRaw comments out are left out.

`crops.go` is the visible area of each camera's raw image that
`src/metadata/identify.cpp` of the same commit gives, transcribed by
hand into data in its order: the columns and rows it trims or the size
it sets by maker, model and raw size, and the black level it sets with
them. Its models told apart by their maker notes' camera id
(`SonyID_ILCE_1` and the like) are listed by the EXIF model LibRaw maps
those ids to. The Sony cameras' crops are transcribed (the section
`makeIs(LIBRAW_CAMERAMAKER_Sony)` of `identify_finetune_dcr`), and the
Olympus ones (the section `makeIs(LIBRAW_CAMERAMAKER_Olympus)` of
`identify`): the trims by raw width and those by the maker note's
camera type, which add up (`OlympusCrop`); and the Panasonic margins by
raw size (`identify_finetune_dcr`'s `pana` table, `PanasonicMarginOf`);
and the Pentax crops by the maker note's camera id and raw size
(`identify_finetune_pentax` and the Pentax section of
`identify_finetune_dcr`, with the CFA patterns they set,
`PentaxCropOf`); and the Fujifilm adjustments by raw width, crop mode
and model (the cases of the Fujifilm section of `identify_finetune_dcr`,
the X-Trans sizes of raw widths 7872, 6336 and 6384 by crop mode among
them, `FujiCropOf`); each other maker's join with
lys's support for its raw images. LibRaw sets no Sony white level per
model beyond its colour table's; of the Olympus white levels it sets
per camera type, only the Stylus 1's applies to the coding lys reads,
and at its 12 bits it is full scale, as lys takes it.

`models.go` is the aliases of `src/metadata/normalize_model.cpp` of the
same commit (so far Olympus's and Panasonic's), by which LibRaw names a camera for its
colour table from its EXIF model.

Only data is carried, no LibRaw code: `Lookup`, `CropOf`, `OlympusCrop`,
`PanasonicMarginOf`, `PentaxCropOf`, `FujiCropOf` and `NormalizedModel` are lys's own, finding an entry as LibRaw reads
its table and tests its cameras (the first that matches, in order).

## Licence

LibRaw is dual-licensed, LGPL 2.1 or CDDL 1.0, at the user's choice.
This table is taken under the **CDDL 1.0** (`LICENSE`, LibRaw's
`LICENSE.CDDL`): its terms are per file, so the table stays CDDL in
`colordata.go` and its source stays available here, and binaries linking
it statically need nothing more. The table is Copyright (C) 2008-2025
LibRaw LLC; most of its matrices come from Adobe DNG Converter, as
LibRaw notes.

## Regenerating

From a checkout of LibRaw at the version above:

```sh
go run gen.go -colordata <LibRaw>/src/tables/colordata.cpp \
  -version 0.22.3 -commit cf02d66eb5c19d4e46df7aee0582e47a4918509a
```

`gen.go` writes the version and commit into `colordata.go`'s header. To
move to a newer LibRaw, regenerate from its tag with its version and
commit, and update them here.
