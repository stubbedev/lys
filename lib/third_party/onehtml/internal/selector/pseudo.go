package selector

// PseudoClass identifies a pseudo-class. The zero value is not a pseudo-class.
type PseudoClass uint8

// Pseudo-classes the parser knows. Names are the CSS names without the colon.
const (
	PseudoNone PseudoClass = iota
	// Logical combinations (take selector lists).
	PseudoIs
	PseudoWhere
	PseudoNot
	PseudoHas
	// Location.
	PseudoAnyLink
	PseudoLink
	PseudoVisited
	PseudoLocalLink
	PseudoTarget
	PseudoTargetWithin
	PseudoScope
	// User action.
	PseudoHover
	PseudoActive
	PseudoFocus
	PseudoFocusVisible
	PseudoFocusWithin
	// Time-dimensional and media state.
	PseudoCurrent
	PseudoPast
	PseudoFuture
	PseudoPlaying
	PseudoPaused
	PseudoSeeking
	PseudoBuffering
	PseudoStalled
	PseudoMuted
	PseudoVolumeLocked
	// Input.
	PseudoAutofill
	PseudoEnabled
	PseudoDisabled
	PseudoReadOnly
	PseudoReadWrite
	PseudoPlaceholderShown
	PseudoDefault
	PseudoChecked
	PseudoIndeterminate
	PseudoValid
	PseudoInvalid
	PseudoInRange
	PseudoOutOfRange
	PseudoRequired
	PseudoOptional
	PseudoUserValid
	PseudoUserInvalid
	// Tree structure.
	PseudoRoot
	PseudoEmpty
	PseudoFirstChild
	PseudoLastChild
	PseudoOnlyChild
	PseudoFirstOfType
	PseudoLastOfType
	PseudoOnlyOfType
	PseudoNthChild
	PseudoNthLastChild
	PseudoNthOfType
	PseudoNthLastOfType
	PseudoNthCol
	PseudoNthLastCol
	// Document and element state.
	PseudoDefined
	PseudoFullscreen
	PseudoModal
	PseudoPictureInPicture
	PseudoPopoverOpen
	PseudoOpen
	PseudoClosed
	// Others.
	PseudoLang
	PseudoDir
	PseudoHost
	PseudoHostContext
	PseudoHasSlotted
	PseudoState
	PseudoHeading
	// PseudoBorderAttr is the one pseudo-class that only the user agent sheet
	// may use: a border attribute that is not equivalent to zero.
	PseudoBorderAttr
	// PseudoListBox is the other: a select element rendered as a list box.
	PseudoListBox
	pseudoClassCount
)

// PseudoElement identifies a pseudo-element. The zero value is none.
type PseudoElement uint8

// Pseudo-elements the parser knows.
const (
	ElementNone PseudoElement = iota
	ElementBefore
	ElementAfter
	ElementFirstLine
	ElementFirstLetter
	ElementMarker
	ElementPlaceholder
	ElementSelection
	ElementBackdrop
	ElementFileSelectorButton
	ElementCue
	ElementCueRegion
	ElementTargetText
	ElementSpellingError
	ElementGrammarError
	ElementDetailsContent
	ElementViewTransition
	ElementViewTransitionGroup
	ElementViewTransitionImagePair
	ElementViewTransitionOld
	ElementViewTransitionNew
	ElementCheckmark
	ElementPickerIcon
	ElementPicker
	ElementScrollMarker
	ElementScrollMarkerGroup
	ElementScrollButton
	ElementColumn
	ElementHighlight
	ElementPart
	ElementSlotted
	ElementSliderThumb
	ElementSliderTrack
	ElementSliderFill
	ElementWebkitSliderThumb
	ElementWebkitSliderRunnableTrack
	ElementMozRangeThumb
	ElementMozRangeTrack
	ElementMozRangeProgress
	elementCount
)

// argKind is how a pseudo-class or pseudo-element takes its parentheses.
type argKind uint8

const (
	argNone         argKind = iota // :hover
	argForgiving                   // :is(), :where()
	argList                        // :not()
	argRelative                    // :has()
	argNth                         // :nth-child(An+B of S)
	argNthPlain                    // :nth-of-type(An+B)
	argLang                        // :lang()
	argDir                         // :dir()
	argCompound                    // :host(), :host-context(), ::slotted()
	argIdent                       // :state(), ::highlight()
	argInts                        // :heading()
	argIdents                      // ::part()
	argCompoundList                // :current()
	argIdentOrStar                 // ::view-transition-group()
	argOptSelector                 // ::cue(), ::cue-region()
	argOptIdent                    // ::picker()
	argScrollButton                // ::scroll-button()
)

const (
	flagUserAction   = 1 << iota // a user action pseudo-class: allowed after any pseudo-element
	flagNotAfterPart             // structural: not allowed after ::part()
	flagTree                     // a pseudo-element that may follow ::part() or ::slotted()
	flagLegacy                   // a pseudo-element that may be written with one colon
	flagOptional                 // the arguments may be left out
	flagInternal                 // only Options.Internal parses it
)

type pseudoInfo struct {
	name  string
	arg   argKind
	flags uint8
}

var classInfo = [pseudoClassCount]pseudoInfo{
	PseudoIs:               {"is", argForgiving, 0},
	PseudoWhere:            {"where", argForgiving, 0},
	PseudoNot:              {"not", argList, 0},
	PseudoHas:              {"has", argRelative, flagNotAfterPart},
	PseudoAnyLink:          {"any-link", argNone, 0},
	PseudoLink:             {"link", argNone, 0},
	PseudoVisited:          {"visited", argNone, 0},
	PseudoLocalLink:        {"local-link", argNone, 0},
	PseudoTarget:           {"target", argNone, 0},
	PseudoTargetWithin:     {"target-within", argNone, 0},
	PseudoScope:            {"scope", argNone, flagNotAfterPart},
	PseudoHover:            {"hover", argNone, flagUserAction},
	PseudoActive:           {"active", argNone, flagUserAction},
	PseudoFocus:            {"focus", argNone, flagUserAction},
	PseudoFocusVisible:     {"focus-visible", argNone, flagUserAction},
	PseudoFocusWithin:      {"focus-within", argNone, flagUserAction},
	PseudoCurrent:          {"current", argCompoundList, flagOptional},
	PseudoPast:             {"past", argNone, 0},
	PseudoFuture:           {"future", argNone, 0},
	PseudoPlaying:          {"playing", argNone, 0},
	PseudoPaused:           {"paused", argNone, 0},
	PseudoSeeking:          {"seeking", argNone, 0},
	PseudoBuffering:        {"buffering", argNone, 0},
	PseudoStalled:          {"stalled", argNone, 0},
	PseudoMuted:            {"muted", argNone, 0},
	PseudoVolumeLocked:     {"volume-locked", argNone, 0},
	PseudoAutofill:         {"autofill", argNone, 0},
	PseudoEnabled:          {"enabled", argNone, 0},
	PseudoDisabled:         {"disabled", argNone, 0},
	PseudoReadOnly:         {"read-only", argNone, 0},
	PseudoReadWrite:        {"read-write", argNone, 0},
	PseudoPlaceholderShown: {"placeholder-shown", argNone, 0},
	PseudoDefault:          {"default", argNone, 0},
	PseudoChecked:          {"checked", argNone, 0},
	PseudoIndeterminate:    {"indeterminate", argNone, 0},
	PseudoValid:            {"valid", argNone, 0},
	PseudoInvalid:          {"invalid", argNone, 0},
	PseudoInRange:          {"in-range", argNone, 0},
	PseudoOutOfRange:       {"out-of-range", argNone, 0},
	PseudoRequired:         {"required", argNone, 0},
	PseudoOptional:         {"optional", argNone, 0},
	PseudoUserValid:        {"user-valid", argNone, 0},
	PseudoUserInvalid:      {"user-invalid", argNone, 0},
	PseudoRoot:             {"root", argNone, flagNotAfterPart},
	PseudoEmpty:            {"empty", argNone, flagNotAfterPart},
	PseudoFirstChild:       {"first-child", argNone, flagNotAfterPart},
	PseudoLastChild:        {"last-child", argNone, flagNotAfterPart},
	PseudoOnlyChild:        {"only-child", argNone, flagNotAfterPart},
	PseudoFirstOfType:      {"first-of-type", argNone, flagNotAfterPart},
	PseudoLastOfType:       {"last-of-type", argNone, flagNotAfterPart},
	PseudoOnlyOfType:       {"only-of-type", argNone, flagNotAfterPart},
	PseudoNthChild:         {"nth-child", argNth, flagNotAfterPart},
	PseudoNthLastChild:     {"nth-last-child", argNth, flagNotAfterPart},
	PseudoNthOfType:        {"nth-of-type", argNthPlain, flagNotAfterPart},
	PseudoNthLastOfType:    {"nth-last-of-type", argNthPlain, flagNotAfterPart},
	PseudoNthCol:           {"nth-col", argNthPlain, flagNotAfterPart},
	PseudoNthLastCol:       {"nth-last-col", argNthPlain, flagNotAfterPart},
	PseudoDefined:          {"defined", argNone, 0},
	PseudoFullscreen:       {"fullscreen", argNone, 0},
	PseudoModal:            {"modal", argNone, 0},
	PseudoPictureInPicture: {"picture-in-picture", argNone, 0},
	PseudoPopoverOpen:      {"popover-open", argNone, 0},
	PseudoOpen:             {"open", argNone, 0},
	PseudoClosed:           {"closed", argNone, 0},
	PseudoLang:             {"lang", argLang, 0},
	PseudoDir:              {"dir", argDir, 0},
	PseudoHost:             {"host", argCompound, flagOptional | flagNotAfterPart},
	PseudoHostContext:      {"host-context", argCompound, flagNotAfterPart},
	PseudoHasSlotted:       {"has-slotted", argList, flagOptional},
	PseudoState:            {"state", argIdent, 0},
	PseudoHeading:          {"heading", argInts, flagOptional | flagNotAfterPart},
	PseudoBorderAttr:       {"-onehtml-border", argNone, flagInternal},
	PseudoListBox:          {"-onehtml-listbox", argNone, flagInternal},
}

var elementInfo = [elementCount]pseudoInfo{
	ElementBefore:                  {"before", argNone, flagTree | flagLegacy},
	ElementAfter:                   {"after", argNone, flagTree | flagLegacy},
	ElementFirstLine:               {"first-line", argNone, flagTree | flagLegacy},
	ElementFirstLetter:             {"first-letter", argNone, flagTree | flagLegacy},
	ElementMarker:                  {"marker", argNone, flagTree},
	ElementPlaceholder:             {"placeholder", argNone, flagTree},
	ElementSelection:               {"selection", argNone, 0},
	ElementBackdrop:                {"backdrop", argNone, 0},
	ElementFileSelectorButton:      {"file-selector-button", argNone, flagTree},
	ElementCue:                     {"cue", argOptSelector, flagOptional},
	ElementCueRegion:               {"cue-region", argOptSelector, flagOptional},
	ElementTargetText:              {"target-text", argNone, 0},
	ElementSpellingError:           {"spelling-error", argNone, 0},
	ElementGrammarError:            {"grammar-error", argNone, 0},
	ElementDetailsContent:          {"details-content", argNone, 0},
	ElementViewTransition:          {"view-transition", argNone, 0},
	ElementViewTransitionGroup:     {"view-transition-group", argIdentOrStar, 0},
	ElementViewTransitionImagePair: {"view-transition-image-pair", argIdentOrStar, 0},
	ElementViewTransitionOld:       {"view-transition-old", argIdentOrStar, 0},
	ElementViewTransitionNew:       {"view-transition-new", argIdentOrStar, 0},
	ElementCheckmark:               {"checkmark", argNone, 0},
	ElementPickerIcon:              {"picker-icon", argNone, 0},
	ElementPicker:                  {"picker", argOptIdent, 0},
	ElementScrollMarker:            {"scroll-marker", argNone, 0},
	ElementScrollMarkerGroup:       {"scroll-marker-group", argNone, 0},
	ElementScrollButton:            {"scroll-button", argScrollButton, 0},
	ElementColumn:                  {"column", argNone, 0},
	ElementHighlight:               {"highlight", argIdent, 0},
	ElementPart:                    {"part", argIdents, 0},
	ElementSlotted:                 {"slotted", argCompound, 0},
	// The parts of a range input (CSS Forms 1) and the vendor names pages use for them.
	ElementSliderThumb:               {"slider-thumb", argNone, 0},
	ElementSliderTrack:               {"slider-track", argNone, 0},
	ElementSliderFill:                {"slider-fill", argNone, 0},
	ElementWebkitSliderThumb:         {"-webkit-slider-thumb", argNone, 0},
	ElementWebkitSliderRunnableTrack: {"-webkit-slider-runnable-track", argNone, 0},
	ElementMozRangeThumb:             {"-moz-range-thumb", argNone, 0},
	ElementMozRangeTrack:             {"-moz-range-track", argNone, 0},
	ElementMozRangeProgress:          {"-moz-range-progress", argNone, 0},
}

var (
	classByName   = map[string]PseudoClass{}
	elementByName = map[string]PseudoElement{}
)

func init() {
	for i := PseudoClass(1); i < pseudoClassCount; i++ {
		classByName[classInfo[i].name] = i
	}
	for i := PseudoElement(1); i < elementCount; i++ {
		elementByName[elementInfo[i].name] = i
	}
}

// String returns the CSS name of the pseudo-class without the colon.
func (p PseudoClass) String() string {
	if p == 0 || p >= pseudoClassCount {
		return ""
	}
	return classInfo[p].name
}

// String returns the CSS name of the pseudo-element without the colons.
func (p PseudoElement) String() string {
	if p == 0 || p >= elementCount {
		return ""
	}
	return elementInfo[p].name
}
