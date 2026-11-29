package decode

import "github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"

var alPartCtx = [2][levels.NBLLevels][levels.NPartitions]uint8{
	{
		{0x00, 0x00, 0x10, 0xff, 0x00, 0x10, 0x10, 0x10, 0xff, 0xff},
		{0x10, 0x10, 0x18, 0xff, 0x10, 0x18, 0x18, 0x18, 0x10, 0x1c},
		{0x18, 0x18, 0x1c, 0xff, 0x18, 0x1c, 0x1c, 0x1c, 0x18, 0x1e},
		{0x1c, 0x1c, 0x1e, 0xff, 0x1c, 0x1e, 0x1e, 0x1e, 0x1c, 0x1f},
		{0x1e, 0x1e, 0x1f, 0x1f, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff},
	}, {
		{0x00, 0x10, 0x00, 0xff, 0x10, 0x10, 0x00, 0x10, 0xff, 0xff},
		{0x10, 0x18, 0x10, 0xff, 0x18, 0x18, 0x10, 0x18, 0x1c, 0x10},
		{0x18, 0x1c, 0x18, 0xff, 0x1c, 0x1c, 0x18, 0x1c, 0x1e, 0x18},
		{0x1c, 0x1e, 0x1c, 0xff, 0x1e, 0x1e, 0x1c, 0x1e, 0x1f, 0x1c},
		{0x1e, 0x1f, 0x1e, 0x1f, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff},
	},
}

var blockSizes = [levels.NBLLevels][levels.NPartitions][2]levels.BlockSize{
	levels.BL128x128: {
		levels.PartitionNone:         {levels.BS128x128},
		levels.PartitionH:            {levels.BS128x64},
		levels.PartitionV:            {levels.BS64x128},
		levels.PartitionTTopSplit:    {levels.BS64x64, levels.BS128x64},
		levels.PartitionTBottomSplit: {levels.BS128x64, levels.BS64x64},
		levels.PartitionTLeftSplit:   {levels.BS64x64, levels.BS64x128},
		levels.PartitionTRightSplit:  {levels.BS64x128, levels.BS64x64},
	},
	levels.BL64x64: {
		levels.PartitionNone:         {levels.BS64x64},
		levels.PartitionH:            {levels.BS64x32},
		levels.PartitionV:            {levels.BS32x64},
		levels.PartitionTTopSplit:    {levels.BS32x32, levels.BS64x32},
		levels.PartitionTBottomSplit: {levels.BS64x32, levels.BS32x32},
		levels.PartitionTLeftSplit:   {levels.BS32x32, levels.BS32x64},
		levels.PartitionTRightSplit:  {levels.BS32x64, levels.BS32x32},
		levels.PartitionH4:           {levels.BS64x16},
		levels.PartitionV4:           {levels.BS16x64},
	},
	levels.BL32x32: {
		levels.PartitionNone:         {levels.BS32x32},
		levels.PartitionH:            {levels.BS32x16},
		levels.PartitionV:            {levels.BS16x32},
		levels.PartitionTTopSplit:    {levels.BS16x16, levels.BS32x16},
		levels.PartitionTBottomSplit: {levels.BS32x16, levels.BS16x16},
		levels.PartitionTLeftSplit:   {levels.BS16x16, levels.BS16x32},
		levels.PartitionTRightSplit:  {levels.BS16x32, levels.BS16x16},
		levels.PartitionH4:           {levels.BS32x8},
		levels.PartitionV4:           {levels.BS8x32},
	},
	levels.BL16x16: {
		levels.PartitionNone:         {levels.BS16x16},
		levels.PartitionH:            {levels.BS16x8},
		levels.PartitionV:            {levels.BS8x16},
		levels.PartitionTTopSplit:    {levels.BS8x8, levels.BS16x8},
		levels.PartitionTBottomSplit: {levels.BS16x8, levels.BS8x8},
		levels.PartitionTLeftSplit:   {levels.BS8x8, levels.BS8x16},
		levels.PartitionTRightSplit:  {levels.BS8x16, levels.BS8x8},
		levels.PartitionH4:           {levels.BS16x4},
		levels.PartitionV4:           {levels.BS4x16},
	},
	levels.BL8x8: {
		levels.PartitionNone:  {levels.BS8x8},
		levels.PartitionH:     {levels.BS8x4},
		levels.PartitionV:     {levels.BS4x8},
		levels.PartitionSplit: {levels.BS4x4},
	},
}

const (
	tx4x4   = levels.Tx4x4
	tx8x8   = levels.Tx8x8
	tx16x16 = levels.Tx16x16
	tx32x32 = levels.Tx32x32
	tx64x64 = levels.Tx64x64
)

var maxTxfmSizeForBs = [levels.NBSSizes][4]levels.TxfmSize{
	levels.BS128x128: {tx64x64, tx32x32, tx32x32, tx32x32},
	levels.BS128x64:  {tx64x64, tx32x32, tx32x32, tx32x32},
	levels.BS64x128:  {tx64x64, tx32x32, 0, tx32x32},
	levels.BS64x64:   {tx64x64, tx32x32, tx32x32, tx32x32},
	levels.BS64x32:   {levels.Rtx64x32, levels.Rtx32x16, tx32x32, tx32x32},
	levels.BS64x16:   {levels.Rtx64x16, levels.Rtx32x8, levels.Rtx32x16, levels.Rtx32x16},
	levels.BS32x64:   {levels.Rtx32x64, levels.Rtx16x32, 0, tx32x32},
	levels.BS32x32:   {tx32x32, tx16x16, levels.Rtx16x32, tx32x32},
	levels.BS32x16:   {levels.Rtx32x16, levels.Rtx16x8, tx16x16, levels.Rtx32x16},
	levels.BS32x8:    {levels.Rtx32x8, levels.Rtx16x4, levels.Rtx16x8, levels.Rtx32x8},
	levels.BS16x64:   {levels.Rtx16x64, levels.Rtx8x32, 0, levels.Rtx16x32},
	levels.BS16x32:   {levels.Rtx16x32, levels.Rtx8x16, 0, levels.Rtx16x32},
	levels.BS16x16:   {tx16x16, tx8x8, levels.Rtx8x16, tx16x16},
	levels.BS16x8:    {levels.Rtx16x8, levels.Rtx8x4, tx8x8, levels.Rtx16x8},
	levels.BS16x4:    {levels.Rtx16x4, levels.Rtx8x4, levels.Rtx8x4, levels.Rtx16x4},
	levels.BS8x32:    {levels.Rtx8x32, levels.Rtx4x16, 0, levels.Rtx8x32},
	levels.BS8x16:    {levels.Rtx8x16, levels.Rtx4x8, 0, levels.Rtx8x16},
	levels.BS8x8:     {tx8x8, tx4x4, levels.Rtx4x8, tx8x8},
	levels.BS8x4:     {levels.Rtx8x4, tx4x4, tx4x4, levels.Rtx8x4},
	levels.BS4x16:    {levels.Rtx4x16, levels.Rtx4x8, 0, levels.Rtx4x16},
	levels.BS4x8:     {levels.Rtx4x8, tx4x4, 0, levels.Rtx4x8},
	levels.BS4x4:     {tx4x4, tx4x4, tx4x4, tx4x4},
}

var txtpFromUVMode = [levels.NUVIntraPredModes]levels.TxfmType{
	levels.DcPred:            levels.DctDct,
	levels.VertPred:          levels.AdstDct,
	levels.HorPred:           levels.DctAdst,
	levels.DiagDownLeftPred:  levels.DctDct,
	levels.DiagDownRightPred: levels.AdstAdst,
	levels.VertRightPred:     levels.AdstDct,
	levels.HorDownPred:       levels.DctAdst,
	levels.HorUpPred:         levels.DctAdst,
	levels.VertLeftPred:      levels.AdstDct,
	levels.SmoothPred:        levels.AdstAdst,
	levels.SmoothVPred:       levels.AdstDct,
	levels.SmoothHPred:       levels.DctAdst,
	levels.PaethPred:         levels.AdstAdst,
}

var compInterPredModes = [levels.NCompInterPredModes][2]levels.InterPredMode{
	levels.NearestMvNearestMv: {levels.NearestMv, levels.NearestMv},
	levels.NearMvNearMv:       {levels.NearMv, levels.NearMv},
	levels.NewMvNewMv:         {levels.NewMv, levels.NewMv},
	levels.GlobalMvGlobalMv:   {levels.GlobalMv, levels.GlobalMv},
	levels.NewMvNearestMv:     {levels.NewMv, levels.NearestMv},
	levels.NewMvNearMv:        {levels.NewMv, levels.NearMv},
	levels.NearestMvNewMv:     {levels.NearestMv, levels.NewMv},
	levels.NearMvNewMv:        {levels.NearMv, levels.NewMv},
}

var partitionTypeCount = [levels.NBLLevels]int{
	levels.BL128x128: int(levels.NPartitions) - 3,
	levels.BL64x64:   int(levels.NPartitions) - 1,
	levels.BL32x32:   int(levels.NPartitions) - 1,
	levels.BL16x16:   int(levels.NPartitions) - 1,
	levels.BL8x8:     int(levels.NSub8x8Partitions) - 1,
}

var txTypesPerSet = [40]levels.TxfmType{
	levels.Idtx, levels.DctDct, levels.AdstAdst, levels.AdstDct, levels.DctAdst,
	levels.Idtx, levels.DctDct, levels.VDct, levels.HDct, levels.AdstAdst, levels.AdstDct, levels.DctAdst,
	levels.Idtx, levels.VDct, levels.HDct, levels.DctDct, levels.AdstDct, levels.DctAdst, levels.FlipadstDct,
	levels.DctFlipadst, levels.AdstAdst, levels.FlipadstFlipadst, levels.AdstFlipadst, levels.FlipadstAdst,
	levels.Idtx, levels.VDct, levels.HDct, levels.VAdst, levels.HAdst, levels.VFlipadst, levels.HFlipadst,
	levels.DctDct, levels.AdstDct, levels.DctAdst, levels.FlipadstDct, levels.DctFlipadst,
	levels.AdstAdst, levels.FlipadstFlipadst, levels.AdstFlipadst, levels.FlipadstAdst,
}

var ymodeSizeContext = [levels.NBSSizes]uint8{
	levels.BS128x128: 3, levels.BS128x64: 3, levels.BS64x128: 3, levels.BS64x64: 3,
	levels.BS64x32: 3, levels.BS64x16: 2, levels.BS32x64: 3, levels.BS32x32: 3,
	levels.BS32x16: 2, levels.BS32x8: 1, levels.BS16x64: 2, levels.BS16x32: 2,
	levels.BS16x16: 2, levels.BS16x8: 1, levels.BS16x4: 0, levels.BS8x32: 1,
	levels.BS8x16: 1, levels.BS8x8: 1, levels.BS8x4: 0, levels.BS4x16: 0,
	levels.BS4x8: 0, levels.BS4x4: 0,
}

var loCtxOffsets = [3][5][5]uint8{
	{
		{0, 1, 6, 6, 21},
		{1, 6, 6, 21, 21},
		{6, 6, 21, 21, 21},
		{6, 21, 21, 21, 21},
		{21, 21, 21, 21, 21},
	}, {
		{0, 16, 6, 6, 21},
		{16, 16, 6, 21, 21},
		{16, 16, 21, 21, 21},
		{16, 16, 21, 21, 21},
		{16, 16, 21, 21, 21},
	}, {
		{0, 11, 11, 11, 11},
		{11, 11, 11, 11, 11},
		{6, 6, 21, 21, 21},
		{6, 21, 21, 21, 21},
		{21, 21, 21, 21, 21},
	},
}

var skipCtx = [5][5]uint8{
	{1, 2, 2, 2, 3},
	{2, 4, 4, 4, 5},
	{2, 4, 4, 4, 5},
	{2, 4, 4, 4, 5},
	{3, 5, 5, 5, 6},
}

var txTypeClass = [levels.NTxTypesPlusLL]levels.TxClass{
	levels.VDct: levels.TxClassV, levels.HDct: levels.TxClassH,
	levels.VAdst: levels.TxClassV, levels.HAdst: levels.TxClassH,
	levels.VFlipadst: levels.TxClassV, levels.HFlipadst: levels.TxClassH,
}

var filterModeToYMode = [5]levels.IntraPredMode{
	levels.DcPred, levels.VertPred, levels.HorPred, levels.HorDownPred, levels.DcPred,
}

var intraModeContext = [levels.NIntraPredModes]uint8{
	levels.DcPred: 0, levels.VertPred: 1, levels.HorPred: 2, levels.DiagDownLeftPred: 3,
	levels.DiagDownRightPred: 4, levels.VertRightPred: 4, levels.HorDownPred: 4, levels.HorUpPred: 4,
	levels.VertLeftPred: 3, levels.SmoothPred: 0, levels.SmoothVPred: 1, levels.SmoothHPred: 2,
	levels.PaethPred: 0,
}

var wedgeCtxLut = [levels.NBSSizes]uint8{
	levels.BS32x32: 6, levels.BS32x16: 5, levels.BS32x8: 8, levels.BS16x32: 4,
	levels.BS16x16: 3, levels.BS16x8: 2, levels.BS8x32: 7, levels.BS8x16: 1, levels.BS8x8: 0,
}

const (
	cflAllowedMask = 1<<levels.BS32x32 | 1<<levels.BS32x16 | 1<<levels.BS32x8 | 1<<levels.BS16x32 |
		1<<levels.BS16x16 | 1<<levels.BS16x8 | 1<<levels.BS16x4 | 1<<levels.BS8x32 | 1<<levels.BS8x16 |
		1<<levels.BS8x8 | 1<<levels.BS8x4 | 1<<levels.BS4x16 | 1<<levels.BS4x8 | 1<<levels.BS4x4
	wedgeAllowedMask = 1<<levels.BS32x32 | 1<<levels.BS32x16 | 1<<levels.BS32x8 | 1<<levels.BS16x32 |
		1<<levels.BS16x16 | 1<<levels.BS16x8 | 1<<levels.BS8x32 | 1<<levels.BS8x16 | 1<<levels.BS8x8
	interintraAllowedMask = 1<<levels.BS32x32 | 1<<levels.BS32x16 | 1<<levels.BS16x32 |
		1<<levels.BS16x16 | 1<<levels.BS16x8 | 1<<levels.BS8x16 | 1<<levels.BS8x8
)

// qmTable is dav1d_qm_tbl[level][chroma][tx]: nil at level 15. The
// rectangular entries name the transposed table, as dav1d stores
// coefficients transposed.
func qmTable(level, chroma int, tx levels.TxfmSize) []uint8 {
	if level >= 15 {
		return nil
	}
	switch tx {
	case levels.Tx4x4:
		return qmTbl4x4[level][chroma][:]
	case levels.Tx8x8:
		return qmTbl8x8[level][chroma][:]
	case levels.Tx16x16:
		return qmTbl16x16[level][chroma][:]
	case levels.Tx32x32, levels.Tx64x64, levels.Rtx64x32, levels.Rtx32x64:
		return qmTbl32x32[level][chroma][:]
	case levels.Rtx4x8:
		return qmTbl8x4[level][chroma][:]
	case levels.Rtx8x4:
		return qmTbl4x8[level][chroma][:]
	case levels.Rtx4x16:
		return qmTbl16x4[level][chroma][:]
	case levels.Rtx16x4:
		return qmTbl4x16[level][chroma][:]
	case levels.Rtx8x16:
		return qmTbl16x8[level][chroma][:]
	case levels.Rtx16x8:
		return qmTbl8x16[level][chroma][:]
	case levels.Rtx8x32:
		return qmTbl32x8[level][chroma][:]
	case levels.Rtx32x8:
		return qmTbl8x32[level][chroma][:]
	case levels.Rtx16x32, levels.Rtx16x64:
		return qmTbl32x16[level][chroma][:]
	case levels.Rtx32x16, levels.Rtx64x16:
		return qmTbl16x32[level][chroma][:]
	}
	return nil
}

var filter2dOf = [levels.NFilters][levels.NFilters]levels.Filter2d{
	levels.Filter8TapRegular: {
		levels.Filter8TapRegular: levels.Filter2d8TapRegular,
		levels.Filter8TapSharp:   levels.Filter2d8TapRegularSharp,
		levels.Filter8TapSmooth:  levels.Filter2d8TapRegularSmooth,
	},
	levels.Filter8TapSharp: {
		levels.Filter8TapRegular: levels.Filter2d8TapSharpRegular,
		levels.Filter8TapSharp:   levels.Filter2d8TapSharp,
		levels.Filter8TapSmooth:  levels.Filter2d8TapSharpSmooth,
	},
	levels.Filter8TapSmooth: {
		levels.Filter8TapRegular: levels.Filter2d8TapSmoothRegular,
		levels.Filter8TapSharp:   levels.Filter2d8TapSmoothSharp,
		levels.Filter8TapSmooth:  levels.Filter2d8TapSmooth,
	},
	levels.FilterBilinear: {
		levels.FilterBilinear: levels.Filter2dBilinear,
	},
}

var filterDir = [levels.N2DFilters][2]levels.FilterMode{
	levels.Filter2d8TapRegular:       {levels.Filter8TapRegular, levels.Filter8TapRegular},
	levels.Filter2d8TapRegularSmooth: {levels.Filter8TapSmooth, levels.Filter8TapRegular},
	levels.Filter2d8TapRegularSharp:  {levels.Filter8TapSharp, levels.Filter8TapRegular},
	levels.Filter2d8TapSharpRegular:  {levels.Filter8TapRegular, levels.Filter8TapSharp},
	levels.Filter2d8TapSharpSmooth:   {levels.Filter8TapSmooth, levels.Filter8TapSharp},
	levels.Filter2d8TapSharp:         {levels.Filter8TapSharp, levels.Filter8TapSharp},
	levels.Filter2d8TapSmoothRegular: {levels.Filter8TapRegular, levels.Filter8TapSmooth},
	levels.Filter2d8TapSmooth:        {levels.Filter8TapSmooth, levels.Filter8TapSmooth},
	levels.Filter2d8TapSmoothSharp:   {levels.Filter8TapSharp, levels.Filter8TapSmooth},
	levels.Filter2dBilinear:          {levels.FilterBilinear, levels.FilterBilinear},
}
