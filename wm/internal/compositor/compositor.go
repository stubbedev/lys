// Package compositor connects backend events to the server and draws each
// output's frames.
package compositor

import (
	"errors"
	"fmt"
	"image"
	"io/fs"
	"os"
	"os/exec"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/stubbedev/lys/desktop/splashframe"
	"github.com/stubbedev/lys/lib/drm"
	lgpu "github.com/stubbedev/lys/lib/gpu"
	"github.com/stubbedev/lys/lib/icontheme"
	gtext "github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/lib/xdg"

	"github.com/stubbedev/lys/wm/internal/alphamodifier"
	"github.com/stubbedev/lys/wm/internal/anim"
	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/backgroundeffect"
	"github.com/stubbedev/lys/wm/internal/binds"
	"github.com/stubbedev/lys/wm/internal/colormanager"
	"github.com/stubbedev/lys/wm/internal/colorrep"
	"github.com/stubbedev/lys/wm/internal/colorspace"
	"github.com/stubbedev/lys/wm/internal/committiming"
	"github.com/stubbedev/lys/wm/internal/contenttype"
	"github.com/stubbedev/lys/wm/internal/ctmcontrol"
	"github.com/stubbedev/lys/wm/internal/data"
	"github.com/stubbedev/lys/wm/internal/dmabuf"
	"github.com/stubbedev/lys/wm/internal/fifo"
	"github.com/stubbedev/lys/wm/internal/frametrace"
	"github.com/stubbedev/lys/wm/internal/gammacontrol"
	"github.com/stubbedev/lys/wm/internal/gpu"
	"github.com/stubbedev/lys/wm/internal/hyprlandsurface"
	"github.com/stubbedev/lys/wm/internal/idle"
	"github.com/stubbedev/lys/wm/internal/inputmethod"
	"github.com/stubbedev/lys/wm/internal/ipc"
	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/output"
	"github.com/stubbedev/lys/wm/internal/outputmanagement"
	"github.com/stubbedev/lys/wm/internal/outputpower"
	shfg "github.com/stubbedev/lys/wm/internal/protocol/server/hyprlandfocusgrab"
	ssb "github.com/stubbedev/lys/wm/internal/protocol/server/systembell"
	sw "github.com/stubbedev/lys/wm/internal/protocol/server/wayland"
	"github.com/stubbedev/lys/wm/internal/region"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/seat"
	"github.com/stubbedev/lys/wm/internal/server"
	"github.com/stubbedev/lys/wm/internal/shell"
	"github.com/stubbedev/lys/wm/internal/shm"
	"github.com/stubbedev/lys/wm/internal/singlepixel"
	"github.com/stubbedev/lys/wm/internal/spawn"
	"github.com/stubbedev/lys/wm/internal/surface"
	"github.com/stubbedev/lys/wm/internal/syncobj"
	"github.com/stubbedev/lys/wm/internal/tabletinput"
	"github.com/stubbedev/lys/wm/internal/tearingcontrol"
	"github.com/stubbedev/lys/wm/internal/wm"
	"github.com/stubbedev/lys/wm/internal/xkb"
	"github.com/stubbedev/lys/wm/internal/xwayland"
)

const (
	Background = render.Color(0xff1e1e2e)
	letterbox  = render.Color(0xff000000)
)

type Config struct {
	Seat              seat.Config
	Cursor            CursorConfig
	WM                wm.Settings
	Binds             []binds.Bind
	Report            func(error)
	ExecOutput        ExecOutput
	Decor             Decor
	Font              *gtext.Typeface
	Icons             *icontheme.Theme
	Rules             []wm.Rule
	Swallow           Swallow
	Proc              fs.ReadFileFS
	Outputs           OutputRules
	PrimaryOutput     *wm.OutputMatch
	VirtualOutputs    []VirtualOutput
	ColorManagement   bool
	Tearing           bool
	Hooks             Hooks
	LidClosedAtStart  bool
	PowerSaverAtStart bool
	InheritTimeout    time.Duration
	InheritGrace      time.Duration
	InheritSettle     time.Duration
	InheritColorGrace time.Duration
	LockGrace         time.Duration
	HoldBound         time.Duration
	HiddenFrame       time.Duration
	SleepGrace        time.Duration
	PowerSaverRate    int
	HDRHold           time.Duration
	HoldOpening       bool
	Splash            func() *splashframe.GreeterFrame
	Animations        anim.Table
	LayerRules        []wm.LayerRule
	WorkspaceRules    []WorkspaceRule
	Gestures          Gestures
	HotCorners        HotCorners
	Overview          OverviewStyle
	Switcher          SwitcherStyle
	Slower            map[render.Speed]Effects
	ClientHotkeys     bool
	CursorBehavior    CursorBehavior
	DeviceOutputs     map[string]wm.OutputMatch
}

type ExecOutput struct {
	Stdout *os.File
	Stderr *os.File
}

type Hooks struct {
	Reload         func() (apply func() error)
	ParseProp      func(key, value string) (wm.Decision, error)
	Exit           func() error
	SwitchVT       func(vt uint32) error
	OpenFrameTrace func(path string, now func() time.Duration) (*frametrace.Recorder, error)
	Lid            LidPolicy
	Spawner        *spawn.Spawner
	Notify         func(summary string) error
}

type LidPolicy struct {
	Sleep     func() error
	OnBattery func() (bool, error)
}

type CursorConfig struct {
	Theme *xcursor.Theme
	Size  int
}

const DefaultCursorSize = 24

type Effects struct {
	Decor      Decor
	Animations anim.Table
	Overview   OverviewStyle
}

var SlowerSpeeds = [...]render.Speed{render.CPUDriver, render.Software}

func PlainSettings() wm.Settings {
	return wm.Settings{
		Collapse:          wm.CollapseEmptySplits,
		Autotile:          wm.Autotile{Enabled: true, Ephemeral: true, MinTrigger: 400, Divisor: 3},
		Peek:              wm.DefaultPeek,
		FloatStep:         wm.DefaultFloatStep,
		FloatPopupWindows: true,
		Scroll:            wm.DefaultScrolling(),
		Layout:            wm.TreeLayout,
	}
}

func DefaultSettings() wm.Settings {
	s := PlainSettings()
	s.Gaps = wm.Gaps{Inner: lookUnit, Outer: wm.Insets{Top: lookUnit, Right: lookUnit, Bottom: lookUnit, Left: lookUnit}}
	return s
}

func PlainConfig(keymap *xkb.Keymap, font *gtext.Typeface, report func(error)) Config {
	return Config{
		Seat:              seat.Config{Keymap: keymap, RepeatRate: seat.DefaultRepeatRate, RepeatDelay: seat.DefaultRepeatDelay},
		Cursor:            CursorConfig{Size: DefaultCursorSize},
		WM:                PlainSettings(),
		Proc:              hostProc(),
		Report:            report,
		ExecOutput:        ExecOutput{Stdout: os.Stdout, Stderr: os.Stderr},
		Decor:             PlainDecor(),
		Font:              font,
		Icons:             icontheme.New(xdg.OS, "", nil),
		InheritTimeout:    DefaultInheritTimeout,
		InheritGrace:      DefaultInheritGrace,
		InheritSettle:     DefaultInheritSettle,
		InheritColorGrace: DefaultInheritColorGrace,
		LockGrace:         DefaultLockGrace,
		HoldBound:         DefaultHoldBound,
		HiddenFrame:       DefaultHiddenFrame,
		SleepGrace:        DefaultSleepGrace,
		PowerSaverRate:    DefaultPowerSaverRate,
		HDRHold:           DefaultHDRHold,
		Gestures:          DefaultGestures(),
		HotCorners:        DefaultHotCorners(),
		Overview:          DefaultOverviewStyle(),
		Switcher:          DefaultSwitcherStyle(),
	}
}

func DefaultConfig(keymap *xkb.Keymap, font *gtext.Typeface, report func(error)) Config {
	cfg := PlainConfig(keymap, font, report)
	cfg.WM, cfg.Decor, cfg.Animations = DefaultSettings(), DefaultDecor(DefaultAccent), anim.MustResolve(anim.DefaultMotion())
	cfg.Slower = map[render.Speed]Effects{}
	for _, s := range SlowerSpeeds {
		l := DefaultLook(s, DefaultAccent)
		cfg.Slower[s] = Effects{Decor: l.Decor, Animations: anim.MustResolve(l.Motion), Overview: l.Overview}
	}
	return cfg
}

type repeatInfoer interface {
	RepeatInfo() (rate, delay int32, advertised bool)
	OnRepeatInfo(func(rate, delay int32))
}

type Compositor struct {
	outputs            []*output.Output
	layout             *output.Manager
	renderer           render.Renderer
	incompletePasses   uint64
	holes              holeWatch
	frames             *frametrace.Recorder
	surfaces           *surface.Manager
	shm                *shm.Manager
	seat               *seat.Seat
	keyboards          []backend.KeyboardLEDs
	deviceOutputs      map[string]wm.OutputMatch
	primaryOutput      *wm.OutputMatch
	devices            []backend.Device
	leds               xkb.Locks
	shell              *shell.Shell
	textures           map[*surface.Surface]texture
	cursorPixels       map[*surface.Surface]*cursorPixels
	uploadRects        []image.Rectangle
	imported           map[*dmabuf.Buffer]importedTexture
	colorrep           *colorrep.Manager
	colorManager       *colormanager.Manager
	colorManagement    bool
	clientHotkeys      bool
	hotkeys            hotkeyState
	plans              colorspace.Plans
	hdr                map[backend.Output]*hdrColor
	capabilities       map[backend.Output]wmipc.OutputCapabilities
	ctms               map[backend.Output]backend.Matrix
	captureTargets     map[*dmabuf.Buffer]render.ReadTarget
	dmabuf             *dmabuf.Manager
	syncobj            *syncobj.Manager
	waits              waitWatch
	importer           dmabufRenderer
	power              *outputpower.Manager
	gamma              *gammacontrol.Manager
	ctm                *ctmcontrol.Manager
	outputConfig       *outputmanagement.Manager
	alpha              *alphamodifier.Manager
	hyprSurfaces       *hyprlandsurface.Manager
	effects            *backgroundeffect.Manager
	fifo               *fifo.Manager
	timing             *committiming.Manager
	tearingHints       *tearingcontrol.Manager
	contentTypes       *contenttype.Manager
	tearing            bool
	inputMethods       *inputmethod.Manager
	outputOverrides    map[string]OutputRule
	lidClosed          bool
	windows            []*window
	stack              []*window
	interaction        *interaction
	preview            *dragPreview
	txn                *transaction
	txnStore           transaction
	holdTimer          *loop.Timer
	hidden             throttle
	sleep              sleeper
	trim               targetTrim
	holdBound          time.Duration
	holdOpening        bool
	holds              HoldStats
	awaited            []*window
	layoutDirty        bool
	dragPending        bool
	dragMovedAt        time.Duration
	releasing          bool
	arrangers          [3]wm.Arranger
	shownArranger      *wm.Arranger
	lagging            bool
	wm                 wm.State
	settings           wm.Settings
	rules              []wm.Rule
	remembered         map[string]remembered
	swallow            Swallow
	proc               fs.ReadFileFS
	procKnown          bool
	procNSDepth        int
	rulesGen           uint64
	decor              Decor
	font               *gtext.Typeface
	icons              *icontheme.Theme
	labels             map[*output.Output]map[labelKey]*label
	stops              map[render.BorderStops]render.Texture
	scenes             map[*output.Output]*scene
	dropped            map[backend.Output]int
	inherited          map[*output.Output]*inheritHold
	inheritFades       map[*output.Output]*inheritedFade
	splash             func() *splashframe.GreeterFrame
	powerFades         map[*output.Output]*powerFade
	splashSaid         bool
	inheritTimeout     time.Duration
	inheritGrace       time.Duration
	inheritSettle      time.Duration
	inheritColorGrace  time.Duration
	colorClaimed       map[backend.Output]bool
	leaving            bool
	inheritCover       region.Set
	outputResources    []*sw.WlOutput
	tabBars            []wm.TabBar
	rings              []wm.GroupRing
	snapRects          []image.Rectangle
	binds              binds.Map
	submap             string
	held               []uint32
	armed              armedBind
	bindFired          []bindFire
	ipcBinds           []ipc.Bind
	modRelease         *modRelease
	repeat             repeat
	slow               slowKeys
	report             func(error)
	seatConfig         seat.Config
	hostRepeat         repeatInfoer
	outputRules        OutputRules
	disabled           []backend.Output
	stalled            []backend.Output
	virtualOutputs     []virtualOutput
	virtualConfig      []VirtualOutput
	mirrors            []*mirror
	toplevelDrags      []*toplevelDrag
	cast               castTarget
	castSize           image.Point
	powerSaver         bool
	panelSaver         bool
	powerSaverRate     int
	hooks              Hooks
	ipcEvents          IPCEvents
	changed            func()
	loop               *loop.Loop
	display            *server.Display
	nextWindow         wm.WindowID
	active             *window
	consumed           []uint32
	tokens             []activationToken
	layers             []*layer
	layerIDs           uint64
	picking            *pick
	barHover           barHover
	lastBarPress       barPress
	debugDraw          *debugOverlays
	recorders          debugRecorders
	data               *data.Manager
	drag               *dragging
	usable             map[*output.Output]image.Rectangle
	layerFocus         *shell.LayerSurface
	focusBy            wm.FocusOrigin
	hovered            *window
	hoverHeld          bool
	stateUpdates       uint64
	relayouts          relayouts
	reached            []reshapedTree
	warps              uint64
	pointerRefreshes   uint64
	focusGrab          *focusGrab
	shown              map[*output.Output][]*surface.Surface
	footprints         map[*surface.Surface]footprint
	contentEpoch       uint64
	committedAt        map[*surface.Surface]uint64
	entered            enteredSurfaces
	cursor             point
	touches            map[int32]touchAt
	virtualTouchBlocks int
	tabletButtons      map[*tabletinput.Tool][]uint32
	cursors            CursorConfig
	pointers           map[cursorKey]*cursorTexture
	hwCursors          map[*output.Output]*hwCursor
	unmanaged          []*xwayland.Window
	selectionWatch     func(data.Kind, data.Source) error
	scope              func(pid int, command string) error
	workAreaWatch      func(image.Rectangle)
	xdragOver          func(*surface.Surface, bool) error
	workArea           image.Rectangle
	xwaylandClients    func(*server.Client) bool
	blanked            map[*output.Output]bool
	lockFade           anim.Tween[float64]
	lockShown          bool
	lockSnapshots      map[*output.Output]*snapshot
	lockWait           *loop.Timer
	lockGrace          time.Duration
	lockBegins         bool
	lockAsked          time.Duration
	idle               *idle.Manager
	extLists           []*extList
	wlrManagers        []*wlrManager
	wsManagers         []*wsManager
	captures           map[*output.Output][]*capture
	reads              map[*asyncRead]struct{}
	cursorReads        map[*cursorRead]struct{}
	offLoopWork        sync.WaitGroup
	captureSessions    []*captureSession
	windowCopies       []*copyFrame
	screencopyDamage   []*screencopyDamage
	cursorSessions     []*cursorSession
	scannedOut         map[*dmabuf.Buffer]*scannedOut
	scannedFree        []*scannedOut
	overlays           map[*output.Output]overlaysShown
	candidates         map[*surface.Surface]*candidacy
	hdrSwitches        map[backend.Output]*hdrSwitch
	timers             []*loop.Timer
	profiles           map[backend.Output]*profile
	hdrHold            time.Duration
	overlayWork        overlayWork
	lookPath           func(string) (string, error)
	environ            func() []string
	readFile           func(path string) ([]byte, error)
	execOutput         ExecOutput
	execs              loop.Serial
	cursorLoader       func(theme *xcursor.Theme, name string, px int) (xcursor.Image, error)
	cursorsLoading     map[cursorKey]struct{}
	labelWork          loop.Serial
	labelsPending      map[labelJob]struct{}
	landed             uint64
	labelSlots         map[*output.Output]map[labelSlot]labelKey
	loadedConfig       func() error
	reloading          int
	capturedPixels     uint64
	lidBusy            bool
	lidAgain           bool
	filled             map[*output.Output]filling
	constraints        map[*surface.Surface]*constraint
	constraint         *constraint
	keyInhibitors      map[*surface.Surface]*shortcutsInhibitor
	inhibiting         *shortcutsInhibitor
	escapeArms         []*escapeArm
	commitDeadlines    []*commitDeadline
	pressWatches       []*pressWatch
	inputCaptures      []*inputCapture
	capturing          *activeCapture
	activations        uint32
	globalShortcuts    []*globalShortcut
	heldShortcuts      []heldShortcut
	cursorGen          uint64
	cursorOps          frame
	cursorShown        []*surface.Surface
	presence           cursorPresence
	animations         anim.Table
	clock              func() time.Duration
	frameTime          time.Duration
	closing            []*closing
	blurGen            uint64
	grain              grainTile
	jellyGen           uint64
	genieStrips        []anim.GenieStrip
	layerRules         []wm.LayerRule
	workspaceRules     []WorkspaceRule
	shownEmpty         map[wm.WorkspaceID]bool
	maskedOps          []drawOp
	blockedScratch     []image.Rectangle
	exceptScratch      []image.Rectangle
	windowDamageFrame  frame
	overview           *overview
	overviewStyle      OverviewStyle
	switcherStyle      SwitcherStyle
	measuredLabel      map[measureKey]int
	switcher           *switcher
	switcherFrames     uint64
	switcherRedraws    uint64
	mru                mru
	mruPending         *window
	walk               *mruWalk
	keptBackdrop       bool
	tallied            tally
	traced             tally
	copiedBytes        atomic.Uint64
	tracedCounts       render.Counts
	gpuLosses          lgpu.Losses
	gpuResets          uint64
	reuploads          uint64
	shmSyncReads       uint64
	switches           map[*output.Output]*workspaceSwitch
	scratchSlideOf     map[*output.Output]*workspaceSwitch
	peeks              map[*output.Output]*peek
	shownScratch       map[string]wm.WorkspaceID
	drawnSwitch        *workspaceSwitch
	gooFrom, gooTo     []*window
	gestures           Gestures
	hotCorners         HotCorners
	hot                hotCornerState
	hold               dragHold
	gesture            gestureInput
	touchGesture       touchGesture
	shownWorkspace     map[string]wm.WorkspaceID
	shaders            map[string]*screenShader
	configProblems     ConfigProblems
	upgradeFailure     UpgradeFailure
	parked             bool
	adopting           *adoption
	noticeDismissed    bool
}

func validate(cfg Config) (binds.Map, error) {
	if cfg.Report == nil {
		return binds.Map{}, errors.New("compositor: Config.Report is nil")
	}
	if cfg.ExecOutput.Stdout == nil || cfg.ExecOutput.Stderr == nil {
		return binds.Map{}, errors.New("compositor: Config.ExecOutput names no file for an exec's stdout or stderr")
	}
	if cfg.Font == nil {
		return binds.Map{}, errors.New("compositor: Config.Font is nil")
	}
	if cfg.Icons == nil {
		return binds.Map{}, errors.New("compositor: Config.Icons is nil")
	}
	if !(cfg.Gestures.Distance > 0) {
		return binds.Map{}, fmt.Errorf("compositor: gesture distance %v is not positive", cfg.Gestures.Distance)
	}
	if s := cfg.Decor.DragPreview.Switch; s.Width < 1 || s.Frames < 1 {
		return binds.Map{}, fmt.Errorf("compositor: drag switch width %d and frames %d must both be at least 1", s.Width, s.Frames)
	}
	if !(cfg.HotCorners.Pressure > 0) {
		return binds.Map{}, fmt.Errorf("compositor: hot corner pressure %v is not positive", cfg.HotCorners.Pressure)
	}
	if cfg.HoldBound <= 0 {
		return binds.Map{}, fmt.Errorf("compositor: layout hold bound %v is not positive", cfg.HoldBound)
	}
	if cfg.PowerSaverRate < 0 {
		return binds.Map{}, fmt.Errorf("compositor: the power saver frame rate %d is negative", cfg.PowerSaverRate)
	}
	if cfg.HiddenFrame <= 0 {
		return binds.Map{}, fmt.Errorf("compositor: hidden surfaces' frame interval %v is not positive", cfg.HiddenFrame)
	}
	if cfg.SleepGrace <= 0 {
		return binds.Map{}, fmt.Errorf("compositor: hidden windows' grace before they sleep %v is not positive", cfg.SleepGrace)
	}
	if cfg.InheritTimeout <= 0 {
		return binds.Map{}, fmt.Errorf("compositor: inherited frame timeout %v is not positive", cfg.InheritTimeout)
	}
	if cfg.InheritGrace <= 0 {
		return binds.Map{}, fmt.Errorf("compositor: inherited frame grace %v is not positive", cfg.InheritGrace)
	}
	if cfg.InheritSettle <= 0 {
		return binds.Map{}, fmt.Errorf("compositor: inherited frame settle %v is not positive", cfg.InheritSettle)
	}
	if cfg.InheritColorGrace <= 0 {
		return binds.Map{}, fmt.Errorf("compositor: inherited colour grace %v is not positive", cfg.InheritColorGrace)
	}
	if cfg.LockGrace <= 0 {
		return binds.Map{}, fmt.Errorf("compositor: the grace a lock has for its picture %v is not positive", cfg.LockGrace)
	}
	for _, b := range [2]render.Border{cfg.Decor.ActiveBorder, cfg.Decor.InactiveBorder} {
		if len(b.Colors()) == 0 {
			return binds.Map{}, errors.New("compositor: a border without a colour; use SolidBorder or GradientBorder")
		}
	}
	if cfg.Cursor.Size <= 0 {
		return binds.Map{}, fmt.Errorf("compositor: cursor size %d is not positive", cfg.Cursor.Size)
	}
	relevant, err := binds.Relevant(cfg.Seat.Keymap)
	if err != nil {
		return binds.Map{}, fmt.Errorf("compositor: %w", err)
	}
	m, err := binds.NewMap(cfg.Binds, relevant)
	if err != nil {
		return binds.Map{}, fmt.Errorf("compositor: %w", err)
	}
	return m, nil
}

func (c *Compositor) adopt(cfg Config, m binds.Map) {
	if e, slower := cfg.Slower[c.renderer.Speed()]; slower {
		cfg.Decor, cfg.Animations, cfg.Overview = e.Decor, e.Animations, e.Overview
	}
	c.cursors, c.settings, c.rules, c.decor, c.font = cfg.Cursor, cfg.WM, slices.Concat(builtinRules, cfg.Rules), cfg.Decor, cfg.Font
	c.report, c.seatConfig, c.outputRules = cfg.Report, cfg.Seat, cfg.Outputs
	c.execOutput = cfg.ExecOutput
	c.adoptBinds(m)
	c.virtualConfig = cfg.VirtualOutputs
	c.deviceOutputs = cfg.DeviceOutputs
	c.primaryOutput = cfg.PrimaryOutput
	c.colorManagement = cfg.ColorManagement
	c.clientHotkeys = cfg.ClientHotkeys
	c.tearing, c.icons, c.inheritTimeout, c.inheritGrace, c.inheritSettle, c.inheritColorGrace, c.lockGrace, c.holdBound = cfg.Tearing, cfg.Icons, cfg.InheritTimeout, cfg.InheritGrace, cfg.InheritSettle, cfg.InheritColorGrace, cfg.LockGrace, cfg.HoldBound
	c.animations, c.layerRules, c.workspaceRules = cfg.Animations, cfg.LayerRules, cfg.WorkspaceRules
	c.swallow, c.proc = cfg.Swallow, cfg.Proc
	c.syncWorkspaceRules()
	c.gestures = cfg.Gestures
	c.hotCorners = cfg.HotCorners
	c.hot.forget()
	c.hidden.every = cfg.HiddenFrame
	c.sleep.grace = cfg.SleepGrace
	c.powerSaverRate = cfg.PowerSaverRate
	c.hdrHold = cfg.HDRHold
	c.capFrameRates()
	c.holdOpening = cfg.HoldOpening
	c.overviewStyle = cfg.Overview
	c.switcherStyle = cfg.Switcher
	c.rulesGen++
}

func New(l *loop.Loop, display *server.Display, b backend.Backend, cfg Config) (*Compositor, error) {
	m, err := validate(cfg)
	if err != nil {
		return nil, err
	}
	c := &Compositor{
		renderer:       b.Renderer(),
		textures:       map[*surface.Surface]texture{},
		imported:       map[*dmabuf.Buffer]importedTexture{},
		captureTargets: map[*dmabuf.Buffer]render.ReadTarget{},
		cursorPixels:   map[*surface.Surface]*cursorPixels{},
		shown:          map[*output.Output][]*surface.Surface{},
		footprints:     map[*surface.Surface]footprint{},
		committedAt:    map[*surface.Surface]uint64{},
		touches:        map[int32]touchAt{},
		labels:         map[*output.Output]map[labelKey]*label{},
		stops:          map[render.BorderStops]render.Texture{},
		switches:       map[*output.Output]*workspaceSwitch{},
		shownWorkspace: map[string]wm.WorkspaceID{},
		scratchSlideOf: map[*output.Output]*workspaceSwitch{},
		peeks:          map[*output.Output]*peek{},
		shownEmpty:     map[wm.WorkspaceID]bool{},
		shownScratch:   map[string]wm.WorkspaceID{},
		shaders:        map[string]*screenShader{},
		scenes:         map[*output.Output]*scene{},
		hdrSwitches:    map[backend.Output]*hdrSwitch{},
		capabilities:   map[backend.Output]wmipc.OutputCapabilities{},
		profiles:       map[backend.Output]*profile{},
		dropped:        map[backend.Output]int{},
		inherited:      map[*output.Output]*inheritHold{},
		inheritFades:   map[*output.Output]*inheritedFade{},
		colorClaimed:   map[backend.Output]bool{},
		powerFades:     map[*output.Output]*powerFade{},
		loop:           l,
		clock:          l.Now,
		display:        display,
		pointers:       map[cursorKey]*cursorTexture{},
		hwCursors:      map[*output.Output]*hwCursor{},
		cursorReads:    map[*cursorRead]struct{}{},
		blanked:        map[*output.Output]bool{},
		lockFade:       anim.NewTween(0.0, anim.Lerp),
		presence:       cursorPresence{grow: anim.NewMotion(1)},
		lockSnapshots:  map[*output.Output]*snapshot{},
		captures:       map[*output.Output][]*capture{},
		reads:          map[*asyncRead]struct{}{},
		scannedOut:     map[*dmabuf.Buffer]*scannedOut{},
		lookPath:       exec.LookPath,
		environ:        os.Environ,
		readFile:       os.ReadFile,
		recorders:      debugRecorders{writeHeap: writeHeapProfile},
		cursorLoader:   loadCursorImage,
		labelsPending:  map[labelJob]struct{}{},
		labelSlots:     map[*output.Output]map[labelSlot]labelKey{},
		filled:         map[*output.Output]filling{},
		constraints:    map[*surface.Surface]*constraint{},
		keyInhibitors:  map[*surface.Surface]*shortcutsInhibitor{},
		usable:         map[*output.Output]image.Rectangle{},
		nextWindow:     1,
		hooks:          cfg.Hooks,
		lidClosed:      cfg.LidClosedAtStart,
		powerSaver:     cfg.PowerSaverAtStart,
		panelSaver:     cfg.PowerSaverAtStart,
	}
	c.hostRepeat, _ = b.(repeatInfoer)
	c.adoptHostRepeat(&cfg)
	c.adopt(cfg, m)
	c.prepareSplash(cfg.Splash)
	if err := c.setup(l, display, b, cfg); err != nil {
		return nil, errors.Join(fmt.Errorf("compositor: %w", err), c.Close())
	}
	if err := c.adoptCursorBehavior(cfg.CursorBehavior); err != nil {
		return nil, errors.Join(err, c.Close())
	}
	if err := c.preloadCursors(c.cursors.Size); err != nil {
		return nil, err
	}
	c.applyLidPolicy()
	if c.hostRepeat != nil {
		c.hostRepeat.OnRepeatInfo(c.hostRepeatChanged)
	}
	return c, nil
}

func (c *Compositor) adoptHostRepeat(cfg *Config) {
	if c.hostRepeat == nil {
		return
	}
	if rate, delay, advertised := c.hostRepeat.RepeatInfo(); advertised {
		cfg.Seat.RepeatRate, cfg.Seat.RepeatDelay = rate, delay
	}
}

func (c *Compositor) hostRepeatChanged(rate, delay int32) {
	if c.seatConfig.RepeatRate == rate && c.seatConfig.RepeatDelay == delay {
		return
	}
	c.seatConfig.RepeatRate, c.seatConfig.RepeatDelay = rate, delay
	if err := errors.Join(c.repeat.stop(), c.seat.SetRepeat(rate, delay)); err != nil {
		c.report(fmt.Errorf("compositor: apply the host's key repeat: %w", err))
	}
}

func (c *Compositor) setup(l *loop.Loop, display *server.Display, b backend.Backend, cfg Config) error {
	var err error
	if err := sandbox(display); err != nil {
		return err
	}
	for _, t := range []struct {
		timer **loop.Timer
		fired func() error
	}{
		{&c.repeat.timer, c.repeatFired},
		{&c.holdTimer, c.holdExpired},
		{&c.slow.timer, c.slowKeyHeld},
		{&c.hidden.timer, c.hiddenFrame},
		{&c.sleep.timer, c.sleepDue},
		{&c.waits.timer, c.sweepWaits},
		{&c.presence.timer, c.cursorIdleExpired},
		{&c.trim.timer, c.trimDue},
	} {
		if *t.timer, err = l.AddTimer(t.fired); err != nil {
			return err
		}
		c.timers = append(c.timers, *t.timer)
	}
	if c.layout, err = output.New(display); err != nil {
		return err
	}
	if c.surfaces, err = surface.New(display, c); err != nil {
		return err
	}
	if c.shm, err = shm.New(display, l, c.renderer, c.renderer.Formats()); err != nil {
		return err
	}
	if err := singlepixel.New(display); err != nil {
		return err
	}
	if c.power, err = outputpower.New(display, c, c.report); err != nil {
		return err
	}
	if c.gamma, err = gammacontrol.New(display, c, c.report); err != nil {
		return err
	}
	if c.ctm, err = ctmcontrol.New(display, c, c.report); err != nil {
		return err
	}
	if c.colorrep, err = colorrep.New(display); err != nil {
		return err
	}
	c.hdr, c.ctms = map[backend.Output]*hdrColor{}, map[backend.Output]backend.Matrix{}
	if err := c.syncColorManagement(); err != nil {
		return err
	}
	if c.outputConfig, err = outputmanagement.New(display, c, c.report); err != nil {
		return err
	}
	if c.alpha, err = alphamodifier.New(display); err != nil {
		return err
	}
	if c.hyprSurfaces, err = hyprlandsurface.New(display); err != nil {
		return err
	}
	if c.effects, err = backgroundeffect.New(display); err != nil {
		return err
	}
	if err := c.effects.Offer(!c.decor.Blur.Withhold); err != nil {
		return err
	}
	if err := c.addPacing(l, display); err != nil {
		return err
	}
	if _, err := display.AddGlobal(ssb.XdgSystemBellV1Interface, bellVersion, c.bindBell); err != nil {
		return err
	}
	if _, err := display.AddGlobal(shfg.HyprlandFocusGrabManagerV1Interface, focusGrabVersion, c.bindFocusGrab); err != nil {
		return err
	}
	if imp, ok := c.renderer.(dmabufRenderer); ok {
		switch c.dmabuf, err = dmabuf.New(display, l, imp, c); {
		case errors.Is(err, gpu.ErrUnsupported):
			c.dmabuf = nil
		case err != nil:
			return err
		default:
			c.importer = imp
		}
	}
	if err := c.explicitSync(l, display); err != nil {
		return err
	}
	if c.idle, err = idle.New(display, l, c.clock, c.updateInhibition); err != nil {
		return err
	}
	if err := c.addVirtualInput(display); err != nil {
		return err
	}
	if err := c.addVirtualTouch(display); err != nil {
		return err
	}
	if err := c.addForeignToplevels(display); err != nil {
		return err
	}
	if err := c.addWorkspaces(display); err != nil {
		return err
	}
	offer, err := captureOffer(c.renderer)
	if err != nil {
		return err
	}
	if err := c.addScreencopy(display, offer); err != nil {
		return err
	}
	if err := c.addImageCapture(display, offer); err != nil {
		return err
	}
	if err := errors.Join(c.addPointerConstraints(display), c.addPointerWarp(display), c.addShortcutsInhibit(display), c.addGlobalShortcuts(display), c.addEscape(display), c.addCommitDeadline(display), c.addCaptureHint(display), c.addDynamicCapture(display), c.addToplevelDrag(display), c.syncHotkeys()); err != nil {
		return err
	}
	if c.data, err = data.New(display, c); err != nil {
		return err
	}
	if c.seat, err = seat.New(display, cfg.Seat, c); err != nil {
		return err
	}
	c.leds = c.seat.Locks()
	if c.inputMethods, err = inputmethod.New(display, c.seat, c); err != nil {
		return err
	}
	if c.shell, err = shell.New(display, l, c); err != nil {
		return err
	}
	if err := b.Start(c); err != nil {
		return fmt.Errorf("start backend: %w", err)
	}
	if err := c.syncVirtualOutputs(); err != nil {
		c.report(err)
	}
	return nil
}

func (c *Compositor) Reconfigure(cfg Config) error {
	if c.parked {
		return errors.New("compositor: the session is moving to another binary")
	}
	m, err := validate(cfg)
	if err != nil {
		return err
	}
	c.adoptHostRepeat(&cfg)
	pending, err := seat.Prepare(cfg.Seat)
	if err != nil {
		return fmt.Errorf("compositor: %w", err)
	}
	gestureErr := c.endDrive()
	c.adopt(cfg, m)
	c.outputOverrides = nil
	c.submap = ""
	c.stateChanged()
	err = errors.Join(gestureErr, c.effects.Offer(!c.decor.Blur.Withhold), c.dropDecor(), c.dropShaders(), c.seat.Reconfigure(pending), c.repeat.stop(), c.adoptCursorBehavior(cfg.CursorBehavior), c.cursorMoved(), c.syncColorManagement(), c.syncHotkeys(), c.applyOutputRules(), c.syncVirtualOutputs(), c.scheduleAll())
	for _, o := range c.outputs {
		c.shaderOf(o)
	}
	c.syncLEDs()
	c.captureKeymapChanged()
	if err != nil {
		c.report(fmt.Errorf("compositor: apply the new config: %w", err))
	}
	return nil
}

func (c *Compositor) dropDecor() error {
	var errs []error
	for o := range c.labels {
		errs = append(errs, c.dropLabels(o))
	}
	return errors.Join(append(errs, c.dropPointers(), c.dropStops(), c.dropGrain(), c.dropOverviewTargets(), c.dropSwitcherTargets())...)
}

func (c *Compositor) explicitSync(l *loop.Loop, display *server.Display) error {
	r, ok := c.renderer.(syncRenderer)
	if !ok || !r.NativeFences() {
		return nil
	}
	node, err := r.RenderNode()
	if errors.Is(err, gpu.ErrUnsupported) {
		return nil
	}
	if err != nil {
		return err
	}
	dev, err := drm.Open(node)
	if err != nil {
		return err
	}
	c.syncobj, err = syncobj.New(display, l, dev, r, c)
	if errors.Is(err, syncobj.ErrNoTimelines) {
		return nil
	}
	return err
}

func (c *Compositor) Close() error {
	c.leaving = true
	for _, sc := range c.scenes {
		sc.stale = true
	}
	errs := []error{c.landInFlight(), c.stopDebugRecorders(), c.closeVirtualOutputs(), c.dropOverview(), c.endReads(), c.dropDecor(), c.dropAllClosing(), c.dropLockSnapshots(), c.endLockWait(), c.dropBlurs(), c.dropShaders()}
	for _, sc := range c.scenes {
		errs = append(errs, sc.dropImage())
	}
	for _, w := range c.windows {
		errs = append(errs, c.dropJelly(w))
	}
	for b, cached := range c.imported {
		errs = append(errs, cached.tex.Destroy())
		delete(c.imported, b)
	}
	for b, t := range c.captureTargets {
		errs = append(errs, t.Destroy())
		delete(c.captureTargets, b)
	}
	if c.dmabuf != nil {
		errs = append(errs, c.dmabuf.Close())
	}
	for s := range c.textures {
		errs = append(errs, c.dropTexture(s))
	}
	for o := range c.inherited {
		errs = append(errs, c.endInherited(o))
	}
	for o := range c.inheritFades {
		errs = append(errs, c.dropInheritedFade(o))
	}
	for o := range c.powerFades {
		errs = append(errs, c.dropPowerFade(o))
	}
	for _, t := range c.timers {
		errs = append(errs, t.Remove())
	}
	for b := range c.hdrSwitches {
		errs = append(errs, c.dropHDRSwitch(b))
	}
	return errors.Join(errs...)
}

func (c *Compositor) Seat() *seat.Seat {
	return c.seat
}

func (c *Compositor) Outputs() []*output.Output {
	return slices.Clone(c.outputs)
}

func (c *Compositor) scheduleAll() error {
	var err error
	for _, o := range c.outputs {
		if e := c.schedule(o); e != nil {
			err = errors.Join(err, e)
		}
	}
	for _, b := range c.stalled {
		err = errors.Join(err, b.ScheduleFrame())
	}
	for _, m := range c.mirrors {
		err = errors.Join(err, m.out.ScheduleFrame())
	}
	return err
}

func (c *Compositor) schedule(o *output.Output) error {
	if !c.demanded(o) {
		c.sceneOf(o).invalidate()
		return nil
	}
	c.hintAnimationStart(o)
	if err := o.Backend().ScheduleFrame(); err != nil {
		return fmt.Errorf("compositor: schedule a frame on %s: %w", o.Backend().Name(), err)
	}
	return nil
}

func (c *Compositor) hintAnimationStart(o *output.Output) {
	hint, ok := o.Backend().(backend.WorkHinter)
	if !ok || c.sceneOf(o).animated || !c.animating(o, c.clock()) {
		return
	}
	size := o.PixelSize()
	hint.ExpectFrameWork(size.X * size.Y)
}

func hintDamage(o *output.Output, d []image.Rectangle) {
	hint, ok := o.Backend().(backend.WorkHinter)
	if !ok {
		return
	}
	pixels := 0
	for _, r := range d {
		pixels += r.Dx() * r.Dy()
	}
	hint.ExpectFrameWork(pixels * o.Scale().ToDevice(1) * o.Scale().ToDevice(1))
}
