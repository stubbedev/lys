---
title: Types
outline: [2, 3]
---

<div v-pre>

# Types

Named types referenced across the config. Every field in the [config reference](/shell/config/) that shows a type like `Color` or `ClickAction` links here.

## AIBackendList {#a-i-backend-list}

See the schema for valid values.

## AIProviderList {#a-i-provider-list}

See the schema for valid values.

## ActiveIndicator {#active-indicator}

Visual indicator style for the active workspace.

| Value | Meaning |
|---|---|
| `"background"` | Entire button gets a colored background. |
| `"underline"` | Small colored bar under the workspace button. |

## AgentApprovals {#agent-approvals}

When a new session of the agents asks.

| Value | Meaning |
|---|---|
| `"rules"` | Before commands, and before changes that the rules of `mcp.confirm` name (default). |
| `"edits"` | Before commands alone, never before it changes files in the project. |
| `"never"` | Never: it runs any command and changes any file that you can. What `mcp` denies stays denied, hooks can still refuse, and a project is still trusted by you alone. |

## AgentEffort {#agent-effort}

How much a model thinks before it answers.

| Value | Meaning |
|---|---|
| `"default"` | What the model does on its own (default). |
| `"none"` | Not at all. |
| `"minimal"` | As little as it can. |
| `"low"` | Little, for tasks that are clear. |
| `"medium"` | Some, for most work. |
| `"high"` | Much, for hard problems. |
| `"xhigh"` | Very much, for long work. |
| `"max"` | As much as it can. |

## AgentHook {#agent-hook}

A program that runs at a moment of a session, and may refuse what is about
to happen.

| Field | Description |
|---|---|
| `event` | When it runs. |
| `command` | The program and its arguments, no line for a shell. |
| `matcher` | A regular expression for the whole name of the tool, or of the kind of agent for `SubagentStop`. Empty for each. |
| `name` | What it is called. Empty for the name of its program. |
| `timeout-seconds` | How many seconds it may take, 600 at most. |

## AgentHookEvent {#agent-hook-event}

A moment of a session.

| Value | Meaning |
|---|---|
| `"PreToolUse"` | Before a call is approved. Refusing denies it. |
| `"PostToolUse"` | After a call. Refusing tells the model the reason. |
| `"UserPromptSubmit"` | Before the model is told a prompt. Refusing ends the turn. |
| `"SessionStart"` | Before the first prompt of a session. |
| `"Stop"` | When the model has given its last answer to a prompt. Refusing has it go on. |
| `"SubagentStop"` | When an agent that a session started is done. Refusing has it go on. |
| `"PreCompact"` | Before the conversation is summed up. Refusing prevents a summary that you asked for. |
| `"PostCompact"` | After the conversation is summed up. |

## AgentLanguageServer {#agent-language-server}

A language server. Of one that lys knows, what is left out stays as it is
known.

| Field | Description |
|---|---|
| `command` | The program and its arguments. |
| `languages` | The id of the language, by the ending or the whole name of a file. |
| `roots` | Files at the top of a project of it. |
| `options` | What it is sent as it starts, its `initializationOptions`. |
| `settings` | Its settings, by their sections. |

## AgentMCPOAuth {#agent-m-c-p-o-auth}

The program that you registered with whoever signs in for a server.

| Field | Description |
|---|---|
| `client-id` | The id of the program. |
| `client-secret` | Its secret. Write it as `${NAME}`. |
| `issuer` | Who it is registered with, where the server does not say. |
| `callback-port` | The port on this machine that it was registered with. Zero for any. |

## AgentMCPServer {#agent-m-c-p-server}

A server of MCP whose tools the agents have: a program that is started, or
one on the web. `${NAME}` in it is a variable of the environment, and
`${NAME:-text}` one with a default.

| Field | Description |
|---|---|
| `enabled` | Whether the agents have it. Off also leaves out the server of this name that a project brings. |
| `command` | The program and its arguments, of a server that is started. |
| `env` | Variables that the program gets beside the common ones. |
| `url` | The address of a server on the web. |
| `transport` | How a server on the web is spoken with. |
| `headers` | Headers that a server on the web is sent. |
| `oauth` | For a server on the web that lets no program register itself. |
| `only-tools` | The only tools of it that are offered. Empty for all. |
| `without-tools` | Tools of it that are not offered. |
| `timeout-seconds` | How many seconds it may take to begin. |

## AgentMCPTransport {#agent-m-c-p-transport}

How a server of MCP on the web is spoken with.

| Value | Meaning |
|---|---|
| `"http"` | As the protocol has it today (default). |
| `"sse"` | As older servers do, with events sent by the server. |

## AgentNotifications {#agent-notifications}

When the agents notify you.

| Value | Meaning |
|---|---|
| `"always"` | When a session is done, failed or waits for you (default). |
| `"questions"` | Only when a session waits for you. |
| `"never"` | Never. |

## AgentSearchConfig {#agent-search-config}

Who searches the web for the agents.

| Field | Description |
|---|---|
| `provider` | Provider that searches. Unless a session never asks, you are asked before what an agent looks for is sent to it. Its API key is kept in the Secret Service. |
| `url` | Address of your own SearXNG, for `searxng`. It has to answer with JSON: `search.formats` in its settings. |

## AgentSearchProvider {#agent-search-provider}

Who searches the web for the agents.

| Value | Meaning |
|---|---|
| `"off"` | The agents cannot search the web (default). |
| `"brave"` | Brave Search, with an API key. |
| `"tavily"` | Tavily, with an API key. |
| `"searxng"` | A SearXNG of your own, at `url`. |

## AgentServerValues {#agent-server-values}

See the schema for valid values.

## AnimationMS {#animation-m-s}

Animation duration in milliseconds, clamped to 0-10000.

Number in `[0, 10000]`.

Serialises as `uint32`.

## AnimationType {#animation-type}

How a surface that comes and goes enters or leaves: the OSD, toasts,
notifications.

| Value | Meaning |
|---|---|
| `"none"` | No transition; surfaces appear and disappear instantly. |
| `"fade"` | Cross-fade opacity in and out. |
| `"slide-up"` | Slide up, in from / out to the bottom edge. |
| `"slide-down"` | Slide down, in from / out to the top edge. |
| `"slide-left"` | Slide left, in from / out to the right edge. |
| `"slide-right"` | Slide right, in from / out to the left edge. |
| `"swing-up"` | Slide up with a rotating swing, in from / out to the bottom edge. |
| `"swing-down"` | Slide down with a rotating swing, in from / out to the top edge. |
| `"swing-left"` | Slide left with a rotating swing, in from / out to the right edge. |
| `"swing-right"` | Slide right with a rotating swing, in from / out to the left edge. |
| `"bounce"` | Scale in from a shrunken state with an elastic overshoot, then settle. |
| `"genie"` | Suck in toward / out to the surface's anchored edge (macOS "genie" minimize, approximated with an affine scale-and-slide). Auto-orients to the edge the surface sits on. |
| `"zoom"` | Scale in smoothly from the center with no overshoot. |
| `"rotate"` | Spin in: rotate into place while scaling up and fading in. |
| `"flip"` | Card flip: open out from a vertical edge (horizontal scale through zero). |
| `"lift"` | Lift away: grow slightly about the center while fading out. |

## AnimationType2 {#animation-type2}

How a surface that comes and goes enters or leaves: the OSD, toasts,
notifications.

| Value | Meaning |
|---|---|
| `"none"` | No transition; surfaces appear and disappear instantly. |
| `"fade"` | Cross-fade opacity in and out. |
| `"slide-up"` | Slide up, in from / out to the bottom edge. |
| `"slide-down"` | Slide down, in from / out to the top edge. |
| `"slide-left"` | Slide left, in from / out to the right edge. |
| `"slide-right"` | Slide right, in from / out to the left edge. |
| `"swing-up"` | Slide up with a rotating swing, in from / out to the bottom edge. |
| `"swing-down"` | Slide down with a rotating swing, in from / out to the top edge. |
| `"swing-left"` | Slide left with a rotating swing, in from / out to the right edge. |
| `"swing-right"` | Slide right with a rotating swing, in from / out to the left edge. |
| `"bounce"` | Scale in from a shrunken state with an elastic overshoot, then settle. |
| `"genie"` | Suck in toward / out to the surface's anchored edge (macOS "genie" minimize, approximated with an affine scale-and-slide). Auto-orients to the edge the surface sits on. |
| `"zoom"` | Scale in smoothly from the center with no overshoot. |
| `"rotate"` | Spin in: rotate into place while scaling up and fading in. |
| `"flip"` | Card flip: open out from a vertical edge (horizontal scale through zero). |
| `"lift"` | Lift away: grow slightly about the center while fading out. |

## AppIconSource {#app-icon-source}

Icon source for app volume entries in the dropdown.

| Value | Meaning |
|---|---|
| `"mapped"` | lys-shell's curated symbolic icons matched by app name. |
| `"native"` | Native application icons reported by PulseAudio. |

## Appearance {#appearance}

Light/dark appearance mode.

`Auto` keeps each provider's own light setting and the configured static
palette as-is. `Light`/`Dark` force the mode: dynamic providers switch their
light flag, and the static palette swaps to its built-in light/dark variant
when one exists.

| Value | Meaning |
|---|---|
| `"auto"` | Follow each provider's own setting / the configured palette. |
| `"light"` | Force the light variant. |
| `"dark"` | Force the dark variant. |

## AudioSource {#audio-source}

An audio source name.

String.

## AutoPlace {#auto-place}

`"auto"` to follow the system time zone's place, or a place: `name`,
`latitude` and `longitude`.

| Value | Meaning |
|---|---|
| `"auto"` | Follow the place of the system time zone. |

## AutoSaverLevel {#auto-saver-level}

| Value | Meaning |
|---|---|
| `"low"` | At the low warning level, 20%. |
| `"critical"` | At the critical warning level, 5%. |
| `"never"` | Never switch automatically. |

## BarAutoHide {#bar-auto-hide}

| Value | Meaning |
|---|---|
| `"never"` | The bar always shows. |
| `"always"` | The bar hides whenever the pointer is not on it. |
| `"windows-overlap"` | The bar hides while a window overlaps it (lys-wm; elsewhere as always). |
| `"fullscreen"` | The bar hides while a window fills its monitor (lys-wm; elsewhere as always). |

## BarAutoHide2 {#bar-auto-hide2}

| Value | Meaning |
|---|---|
| `"never"` | The bar always shows. |
| `"always"` | The bar hides whenever the pointer is not on it. |
| `"windows-overlap"` | The bar hides while a window overlaps it (lys-wm; elsewhere as always). |
| `"fullscreen"` | The bar hides while a window fills its monitor (lys-wm; elsewhere as always). |

## BarButtonVariant {#bar-button-variant}

Visual style variants for bar buttons.

| Value | Meaning |
|---|---|
| `"basic"` | Icon + label, minimal background. |
| `"block-prefix"` | Icon in colored pill container that blends into button edge. |
| `"icon-square"` | Button background with colored icon container inside. |

## BarCount {#bar-count}

Frequency bar count clamped to 1-256.

Number in `[1, 256]`.

Serialises as `uint16`.

## BarGroup {#bar-group}

Named group of modules. The name becomes a CSS ID selector.

| Field | Description |
|---|---|
| `name` | Unique name for CSS targeting (becomes `#name` selector). |
| `modules` | Modules contained in this group. |

## BarItem {#bar-item}

One entry in a bar layout section (`left`, `center`, or `right`).

Three shapes are accepted, all interchangeable in the same list:

- A plain module name: `clock`
- A module with a CSS class for per-instance styling: `{module: clock, class: primary}`
- A named group that wraps several modules in a shared container, addressable by CSS ID

The modules of a group share one box and sit closer together. The default layout has `battery`, `audio`, `microphone`, `bluetooth`, `network` and `notifications` in a group named `status`.

### Examples

```yaml
bar:
  layout:
    - monitor: "*"

      # Plain module
      left: [dashboard]

      # Mix of plain and classed modules on the same side
      center:
        - clock
        - {module: clock, class: secondary}

      # Named group (CSS ID `#status`)
      right:
        - {name: status, modules: [battery, network, audio]}

    # Modules listed on their own keep their own boxes, status modules too
    - monitor: DP-2
      right: [brightness, battery, audio]

    # Groups can hold classed modules too
    - monitor: DP-3
      left:
        - name: clocks
          modules:
            - {module: clock, class: local}
            - {module: world-clock, class: remote}
```

## BarLayout {#bar-layout}

Layout configuration for a bar on a specific monitor.

### Examples

```yaml
# Single modules
bar:
  layout:
    - monitor: "*"
      left: [dashboard]
      center: [clock]
      right: [systray]

    # Module with custom CSS class for per-instance styling
    - monitor: DP-1
      left:
        - {module: clock, class: primary-clock}
        - clock
      center: [media]

    # Grouped modules (share a visual container, CSS-targetable by name)
    - monitor: DP-2
      left:
        - {name: status, modules: [battery, network]}

    # Groups can also contain classed modules
    - monitor: DP-3
      left:
        - name: clocks
          modules:
            - {module: clock, class: local}
            - {module: world-clock, class: remote}

    # Modules listed on their own keep their own boxes, status modules too
    - monitor: DP-4
      right: [brightness, battery, audio]

    # Inherit from another layout
    - monitor: "*"
      left: [dashboard]
      center: [clock]
      right: [systray]
    - monitor: HDMI-1
      extends: "*"
      right: [audio, systray]  # Override just this section

    # Hide bar on a specific monitor
    - monitor: HDMI-2
      show: false
```

Only a group the layout names shares one box and the module spacing between its members; every module a section lists on its own keeps its own box, spaced from its neighbours by the group spacing.

| Field | Description |
|---|---|
| `monitor` | Monitor connector name (e.g., `"DP-1"`) or `"*"` for all monitors. |
| `extends` | Inherit from another layout by its monitor value (e.g., `"*"`). |
| `show` | Whether the bar is visible on this monitor. |
| `auto-hide` | When the bar hides on this monitor; unset follows `bar.auto-hide`. |
| `left` | Modules in the left section. |
| `center` | Modules in the center section. |
| `right` | Modules in the right section. |

## BarModule {#bar-module}

Bar module name. Built-in modules or custom modules with a `custom-<id>` pattern.

One of: `"agents"`, `"audio"`, `"background-apps"`, `"battery"`, `"bitwarden"`, `"bluetooth"`, `"brightness"`, `"cava"`, `"clock"`, `"control-center"`, `"cpu"`, `"dashboard"`, `"focus"`, `"idle-inhibit"`, `"keybind-mode"`, `"keyboard-input"`, `"mail"`, `"media"`, `"microphone"`, `"minimized-windows"`, `"netstat"`, `"network"`, `"nightlight"`, `"notifications"`, `"power"`, `"power-profiles"`, `"ram"`, `"recorder"`, `"screenshot"`, `"separator"`, `"storage"`, `"systray"`, `"todos"`, `"treeman"`, `"weather"`, `"window-title"`, `"workspaces"`, `"world-clock"`.

String matching `^custom-[a-z0-9-]+$`.

## BedrockRegion {#bedrock-region}

One of: `"us-east-1"`, `"us-east-2"`, `"us-west-2"`, `"ca-central-1"`, `"sa-east-1"`, `"eu-central-1"`, `"eu-central-2"`, `"eu-north-1"`, `"eu-south-1"`, `"eu-south-2"`, `"eu-west-1"`, `"eu-west-2"`, `"eu-west-3"`, `"ap-northeast-1"`, `"ap-northeast-2"`, `"ap-northeast-3"`, `"ap-south-1"`, `"ap-south-2"`, `"ap-southeast-1"`, `"ap-southeast-2"`, `"us-gov-east-1"`, `"us-gov-west-1"`.

## BitwardenPassphrasePreset {#bitwarden-passphrase-preset}

A passphrase of words from the EFF large wordlist the Bitwarden
dropdown's generator makes and copies.

### Example

```yaml
modules: {bitwarden: {generator-passphrases: [{name: Spoken, words: 5, separator: " ", capitalize: false, number: false}]}}
```

| Field | Description |
|---|---|
| `name` | Name the generator lists the preset by. |
| `words` | Number of words, 3-20. |
| `separator` | Text between the words. |
| `capitalize` | Capitalize the first letter of every word. |
| `number` | Append a digit to one of the words. |

## BitwardenPasswordPreset {#bitwarden-password-preset}

A random-character password the Bitwarden dropdown's generator makes
and copies.

### Example

```yaml
modules: {bitwarden: {generator-passwords: [{name: PIN-safe, length: 12, charsets: [uppercase, digits], avoid-ambiguous: true}]}}
```

| Field | Description |
|---|---|
| `name` | Name the generator lists the preset by. |
| `length` | Length in characters, 5-128. |
| `charsets` | Character classes to draw from; each appears at least once. |
| `avoid-ambiguous` | Leave out the easily confused characters `l`, `I`, `O`, `0` and `1`. |

## BitwardenServer {#bitwarden-server}

A Bitwarden server: `bitwarden.com`, `bitwarden.eu`, or a self-hosted
server's (or Vaultwarden's) base URL, e.g. `https://vault.example.com`.

String.

## BorderLocation {#border-location}

Border placement for bar buttons.

| Value | Meaning |
|---|---|
| `"none"` | No border. |
| `"top"` | Border on top edge only. |
| `"bottom"` | Border on bottom edge only. |
| `"left"` | Border on left edge only. |
| `"right"` | Border on right edge only. |
| `"all"` | Border on all edges. |

## CalendarReminder {#calendar-reminder}

How long before something is due its reminder comes.

| Value | Meaning |
|---|---|
| `"none"` | No reminder (default). |
| `"at-start"` | When it starts. |
| `"5-minutes"` | 5 minutes before. |
| `"10-minutes"` | 10 minutes before. |
| `"15-minutes"` | 15 minutes before. |
| `"30-minutes"` | 30 minutes before. |
| `"1-hour"` | An hour before. |
| `"2-hours"` | 2 hours before. |
| `"1-day"` | A day before. |
| `"1-week"` | A week before. |

## CavaDirection {#cava-direction}

Bar growth direction relative to the bar's attached screen edge.

| Value | Meaning |
|---|---|
| `"normal"` | Bars grow away from the attached edge. |
| `"reverse"` | Bars grow toward the attached edge. |
| `"mirror"` | Bars grow symmetrically from center. |

## CavaInput {#cava-input}

Audio capture backend.

| Value | Meaning |
|---|---|
| `"pipe-wire"` | PipeWire multimedia server. |
| `"pulse"` | PulseAudio sound server. |
| `"alsa"` | Advanced Linux Sound Architecture. |
| `"jack"` | JACK Audio Connection Kit. |
| `"fifo"` | Named pipe (FIFO) input. |
| `"port-audio"` | PortAudio cross-platform library. |
| `"sndio"` | sndio audio subsystem (BSD). |
| `"oss"` | Open Sound System (legacy). |
| `"shmem"` | Shared memory input. |
| `"winscap"` | Windows audio capture (WASAPI). |

## CavaStyle {#cava-style}

Visualization rendering style.

| Value | Meaning |
|---|---|
| `"bars"` | Rectangular frequency bars. |
| `"wave"` | Smooth curve connecting bar peaks. |
| `"peaks"` | Bars with floating peak indicators that decay over time. |

## ClassedModule {#classed-module}

A module with an associated CSS class for custom styling.

| Field | Description |
|---|---|
| `module` | The module type. |
| `class` | CSS class added to the module's GTK widget. |

## ClickAction {#click-action}

String.

## ClipboardMiB {#clipboard-mi-b}

Clipboard budget in MiB.

Number in `[8, 1024]`.

Serialises as `uint32`.

## ColorFormat {#color-format}

| Value | Meaning |
|---|---|
| `"hex"` | `#RRGGBB`. |
| `"rgb"` | `rgb(r, g, b)`, each channel 0-255. |
| `"hsl"` | `hsl(h, s%, l%)`. |
| `"hsv"` | `hsv(h, s%, v%)`. |
| `"oklch"` | `oklch(L% C h)`, as CSS Color 4 writes it. |
| `"cmyk"` | `cmyk(c%, m%, y%, k%)`, converted without a color profile. |

## ColorValue {#color-value}

CSS token, hex color (#rgb, #rgba, #rrggbb, or #rrggbbaa), 'transparent', or 'auto'

| Value | Meaning |
|---|---|
| `"bg-base"` | `--bg-base` - Application background. |
| `"bg-surface"` | `--bg-surface` - Elevated surfaces. |
| `"bg-surface-elevated"` | `--bg-surface-elevated` - Subtle elevation from surface (buttons on surface). |
| `"bg-elevated"` | `--bg-elevated` - Higher elevation surfaces. |
| `"bg-overlay"` | `--bg-overlay` - Popovers, dialogs. |
| `"bg-hover"` | `--bg-hover` - Hover state background. |
| `"bg-active"` | `--bg-active` - Active/pressed state background. |
| `"bg-selected"` | `--bg-selected` - Selected item background. |
| `"fg-default"` | `--fg-default` - Primary text color. |
| `"fg-muted"` | `--fg-muted` - Secondary text color. |
| `"fg-subtle"` | `--fg-subtle` - Tertiary/hint text color. |
| `"fg-on-accent"` | `--fg-on-accent` - Text color on accent backgrounds. |
| `"accent"` | `--accent` - Primary accent color. |
| `"accent-subtle"` | `--accent-subtle` - Subtle accent background. |
| `"accent-hover"` | `--accent-hover` - Accent hover state. |
| `"status-error"` | `--status-error` - Error state color. |
| `"status-warning"` | `--status-warning` - Warning state color. |
| `"status-success"` | `--status-success` - Success state color. |
| `"status-info"` | `--status-info` - Info state color. |
| `"status-error-subtle"` | `--status-error-subtle` - Subtle error background. |
| `"status-warning-subtle"` | `--status-warning-subtle` - Subtle warning background. |
| `"status-success-subtle"` | `--status-success-subtle` - Subtle success background. |
| `"status-info-subtle"` | `--status-info-subtle` - Subtle info background. |
| `"status-error-hover"` | `--status-error-hover` - Error hover state. |
| `"red"` | `--red` - Red color for stylistic/decorative use. |
| `"yellow"` | `--yellow` - Yellow color for stylistic/decorative use. |
| `"green"` | `--green` - Green color for stylistic/decorative use. |
| `"blue"` | `--blue` - Blue color for stylistic/decorative use. |
| `"border-subtle"` | `--border-subtle` - Subtle border color. |
| `"border-default"` | `--border-default` - Default border color. |
| `"border-strong"` | `--border-strong` - Strong border color. |
| `"border-accent"` | `--border-accent` - Accent-colored border. |
| `"border-error"` | `--border-error` - Error state border. |

One of: `"transparent"`, `"auto"`.

String matching `^#([0-9a-fA-F]{3}|[0-9a-fA-F]{4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`.

## Command {#command}

A shell command line.

String.

## ControlCenterSection {#control-center-section}

One section of the control center.

| Value | Meaning |
|---|---|
| `"tiles"` | The Wi-Fi, Bluetooth, airplane mode and Do Not Disturb tiles |
| `"sound"` | The output volume, its mute, and the output device |
| `"microphone"` | The input volume, its mute, and the input device |
| `"brightness"` | The display brightness, while a backlight is there |
| `"media"` | The playing media, while a player is active |

## CursorTheme {#cursor-theme}

An Xcursor theme name.

String.

## CyclingInterval {#cycling-interval}

Cycling interval in minutes, minimum 1.

Number `>= 1`.

Serialises as `uint64`.

## CyclingMode {#cycling-mode}

Wallpaper cycling order.

| Value | Meaning |
|---|---|
| `"sequential"` | Alphabetical order. |
| `"shuffle"` | Random order. |

## Directory {#directory}

A directory path.

String.

## DisplayMode {#display-mode}

What identifies a workspace in the UI.

| Value | Meaning |
|---|---|
| `"label"` | Show workspace number or name. |
| `"icon"` | Show icon from `workspace-map` (falls back to label if unmapped). |
| `"none"` | Show nothing - only app icons visible. |

## DndWindow {#dnd-window}

A stretch of time on some days of the week: `days` (every day when
left out), `from` and `to` as `HH:MM`.

| Field | Description |
|---|---|
| `days` | Days the window starts on; every day when left out. |
| `from` | When the window starts, as HH:MM. |
| `to` | When the window ends, as HH:MM: the next day when not after `from`. |

## DockEdge {#dock-edge}

Screen edge the dock sits on.

| Value | Meaning |
|---|---|
| `"bottom"` | Bottom edge of the screen. |
| `"left"` | Left edge of the screen. |
| `"right"` | Right edge of the screen. |

## DropdownSize {#dropdown-size}

Size override for a dropdown foldout panel.

Left out, the dropdown has its built-in width and the height of its
content. The width is a [`Size`]: a multiplier (`1.5`) or pixels
(`"480px"`). The height is pixels only.

| Field | Description |
|---|---|
| `width` | Panel width override. Unset uses the built-in default width. |
| `height` | Most height of a panel, in pixels (`"400px"`), before its lists scroll. Left out, a panel grows up to the monitor's height. |

## DynamicLauncherConfig {#dynamic-launcher-config}

Launcher installation policy.

| Field | Description |
|---|---|
| `install-token-apps` | App ids granted an install token, with which they install desktop launchers with no confirmation dialog (a software center, such as `org.gnome.Software`). Every other app asks the user. |

## ExecutionMode {#execution-mode}

Execution mode for custom module commands.

| Value | Meaning |
|---|---|
| `"poll"` | Run command at regular intervals defined by `interval-ms`. Best for commands that complete quickly and return current state (e.g., reading a file, querying system status). |
| `"watch"` | Spawn long-running process and update display on each stdout line. Best for event-driven updates without polling overhead (e.g., `pactl subscribe`, `inotifywait`, `tail -f`). Configure `restart-policy` to control restarts after exit. |

## FitMode {#fit-mode}

Image scaling mode.

| Value | Meaning |
|---|---|
| `"fill"` | Scale to cover entire display, cropping excess. |
| `"fit"` | Scale to fit within display, letterboxing if needed. |
| `"center"` | Display at original size, centered. |
| `"stretch"` | Stretch to exactly fill, ignoring aspect ratio. |

## FitMode2 {#fit-mode2}

Image scaling mode.

| Value | Meaning |
|---|---|
| `"fill"` | Scale to cover entire display, cropping excess. |
| `"fit"` | Scale to fit within display, letterboxing if needed. |
| `"center"` | Display at original size, centered. |
| `"stretch"` | Stretch to exactly fill, ignoring aspect ratio. |

## FontWeightClass {#font-weight-class}

Font weight class for typography.

Maps to CSS classes like `.weight-normal`, `.weight-bold`, etc.
Uses the existing `--weight-*` tokens defined in the stylesheet.

| Value | Meaning |
|---|---|
| `"normal"` | Normal weight (--weight-normal: 400). |
| `"medium"` | Medium weight (--weight-medium: 500). |
| `"semibold"` | Semi-bold weight (--weight-semibold: 600). |
| `"bold"` | Bold weight (--weight-bold: 700). |

## Framerate {#framerate}

Visualization framerate clamped to 1-360 fps.

Number in `[1, 360]`.

Serialises as `uint32`.

## FrequencyHz {#frequency-hz}

Frequency value in Hz, minimum 1 Hz.

Cross-field constraints (high_cutoff > low_cutoff, samplerate/2 > high_cutoff)
are validated at the service builder.

Number `>= 1`.

Serialises as `uint32`.

## HexColor {#hex-color}

GTK4 CSS hex color (#rgb, #rgba, #rrggbb, or #rrggbbaa)

String matching `^#([0-9a-fA-F]{3}|[0-9a-fA-F]{4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`.

## IconPosition {#icon-position}

Icon position within bar buttons.

| Value | Meaning |
|---|---|
| `"start"` | Icon before label (left for horizontal, top for vertical bars). |
| `"end"` | Icon after label (right for horizontal, bottom for vertical bars). |

## IconSource {#icon-source}

Source for resolving notification icons.

| Value | Meaning |
|---|---|
| `"automatic"` | Use per-notification images when provided, otherwise lys-shell's mapped icon. |
| `"mapped"` | Always use lys-shell's mapped icons regardless of what the app provides. |
| `"application"` | Use the full application icon chain, falling back to mapped if unavailable. |

## IconTheme {#icon-theme}

An icon theme name.

String.

## IconWeight {#icon-weight}

| Value | Meaning |
|---|---|
| `"regular"` | The stroke the icons are designed with. |
| `"bold"` | One whole pixel step heavier at every scale. |

## IdleAttention {#idle-attention}

What a look through the camera before the dim may change.

| Value | Meaning |
|---|---|
| `"off"` | No check: the dim runs at its idle time. |
| `"postpone-dim"` | A face turned to the screen postpones the dim. |
| `"sooner-when-absent"` | A face postpones the dim; nobody there brings the lock and screen-off within 30s. |

## IdleDimPercent {#idle-dim-percent}

Percentage from 1 to 100.

Number in `[1, 100]`.

Serialises as `struct`.

## IdleInhibitDuration {#idle-inhibit-duration}

Idle inhibit duration in whole minutes, 0 for indefinite.

Number in `[0, 71582788]`.

Serialises as `uint32`.

## IdleTimeout {#idle-timeout}

Idle time as a duration (`90s`, `5m`, `1h30m`) from 1s up, or `never`.

String matching `^(never|([0-9]+(\.[0-9]+)?(ns|us|µs|ms|s|m|h))+)$`.

## IdleTimeouts {#idle-timeouts}

Idle timeouts on AC and on battery.

| Field | Description |
|---|---|
| `ac` | Timeout on AC power. |
| `battery` | Timeout on battery. |

## LabelMode {#label-mode}

When a bar module shows its label beside its icon.

| Value | Meaning |
|---|---|
| `"always"` | The label always shows beside the icon. |
| `"hover"` | The icon alone at rest; the label grows out beside it while the pointer is on the module. |
| `"never"` | The icon alone; the label never shows. |

## LabelStrategy {#label-strategy}

What identifies each workspace's label.

| Value | Meaning |
|---|---|
| `"index"` | Always show the index (e.g. `1`, `2`, `3`). |
| `"name-or-index"` | Show the name when set, fall back to the index. |
| `"name-only"` | Show only the name; unnamed workspaces show nothing. |
| `"index-and-name"` | Show both, joined as `"1: web"`. Unnamed workspaces show the index alone. |

## LauncherAIBackend {#launcher-a-i-backend}

One external chat backend, keyed in `launcher.search.ai.backends` by its
id. The program keeps its own configuration and credentials; the shell
adds no secret to the command line and runs nothing until a chat sends a
turn.

| Field | Description |
|---|---|
| `kind` | Connection kind: a child `command` on stdin/stdout, or a Unix `socket`. |
| `command` | Executable of a `command` backend, resolved on `$PATH` when it is used. |
| `args` | Arguments of a `command` backend, passed literally. |
| `socket` | Unix socket of a `socket` backend, connected when a turn is sent. |
| `working-dir` | Working directory of a `command` backend; empty uses the shell's. |
| `timeout-seconds` | Timeout in seconds for one turn; zero uses the shared AI timeout. |

## LauncherAICommand {#launcher-a-i-command}

A saved AI prompt. `{selection}`, `{clipboard}` and `{argument}` (or
`{argument:name}`) are filled when it runs.

| Field | Description |
|---|---|
| `name` | Name shown and searched. |
| `prompt` | Prompt sent to the provider. |
| `keyword` | Extra word it is found by. |

## LauncherAIConfig {#launcher-a-i-config}

AI providers, saved AI commands and tool calling. Nothing is sent until a
provider is configured and the user asks.

| Field | Description |
|---|---|
| `provider` | Provider asked by default, by its id; empty asks the first configured provider. An id of a configured backend selects that backend too when `backend` is empty. |
| `backend` | External chat backend asked by default, by its id; empty uses `provider`. |
| `default-model` | Default model: `provider/model`, or a model id of the default provider. Empty asks the provider's default model. |
| `recent-models` | Recently used models, newest first, each as `provider/model`. |
| `providers` | Providers the launcher can ask, keyed by id. |
| `backends` | External chat backends the launcher can chat through, keyed by id. |
| `commands` | Saved AI commands, each a prompt with placeholders. |
| `timeout-seconds` | How many seconds a provider may send nothing before a request to it fails; zero uses 60. An answer still being written has no limit. |

## LauncherAIModel {#launcher-a-i-model}

One model an AI provider offers.

| Field | Description |
|---|---|
| `id` | Model id sent in each request. |
| `context-limit` | Context window in tokens; zero has Anthropic asked for it, and leaves it unknown with other providers. |
| `capabilities` | What the model can do (for example `tools`, `vision`, `reasoning`). A list without `vision` has chats refuse pictures; an empty one leaves it unknown, and they are sent. |
| `price` | What it costs; left out, the price that lys knows of the model at the address of this provider. |

## LauncherAIModelPrice {#launcher-a-i-model-price}

What a million tokens of a model cost, in US dollars; zero for one that is
not charged for by the token.

| Field | Description |
|---|---|
| `input` | Tokens it reads. |
| `output` | Tokens it writes. |
| `cache-read` | Tokens it reads again from its cache; as `input` when left out. |
| `cache-write` | Tokens it puts in its cache; as `input` when left out. |

## LauncherAIProvider {#launcher-a-i-provider}

One AI provider to ask, under its id in `launcher.search.ai.providers`.
Its API key is kept in the Secret Service, not here.

| Field | Description |
|---|---|
| `type` | Type: `anthropic`, `openai`, Google's `gemini`, Amazon Bedrock (`bedrock`), Azure OpenAI (`azure`), Google's Vertex AI (`vertex`), an OpenAI-compatible endpoint (`openai-compat`), or a server of models: `ollama`, `lmstudio`, `llamacpp`, `litellm` or `omlx`. |
| `base-url` | Base URL of the endpoint; empty uses the type's default, that of the `region` for `bedrock` and of the `location` for `vertex`. `azure` and `openai-compat` have none and need one. |
| `region` | AWS region that Amazon Bedrock is asked in; `bedrock` needs one, and no other type has any. |
| `api-version` | Version of Azure's API, as `2025-04-01-preview`; empty asks the one that has no versions. Only `azure` has any. |
| `project` | Google Cloud project that Vertex AI is asked in; `vertex` needs one, and no other type has any. |
| `location` | Location that Vertex AI is asked in, as `global` or `europe-west1`; `vertex` needs one, and no other type has any. |
| `headers` | Extra HTTP headers sent with every request. `${NAME}` in a value is a variable of the environment or of a `.env` file. |
| `discover-models` | Discover the provider's models when models are listed. |
| `models` | Models known for this provider. |
| `default-model` | Default model id for this provider; empty uses the first. |
| `recent-models` | Recently used model ids for this provider, newest first. |
| `timeout-seconds` | How many seconds this provider may send nothing before a request to it fails; zero uses the shared timeout. |
| `http1-only` | Speak HTTP/1.1 with this provider and never HTTP/2, for a gateway that refuses long requests over HTTP/2. |

## LauncherAlias {#launcher-alias}

A word that puts a row of the search panel first.

| Field | Description |
|---|---|
| `alias` | What is typed. |
| `row` | The row it puts first, as `<source>/<row>`. |

## LauncherBackendKind {#launcher-backend-kind}

How an external chat backend is reached.

| Value | Meaning |
|---|---|
| `"command"` | A child process speaking the line-delimited JSON protocol on its stdin and stdout. |
| `"socket"` | A Unix socket speaking the same line-delimited JSON protocol. |

## LauncherCase {#launcher-case}

Case handling (collapses rofi `-case-sensitive`/`-case-smart`).

| Value | Meaning |
|---|---|
| `"insensitive"` | Always case-insensitive. |
| `"smart"` | Sensitive only when the query contains an uppercase char. |
| `"sensitive"` | Always case-sensitive. |

## LauncherCombiConfig {#launcher-combi-config}

combi mode settings.

| Field | Description |
|---|---|
| `modes` | Modes merged into the combined list. |
| `display-format` | Row template. |
| `files` | Find files by name in the combined list (`!files` alone), in `search.file-roots`, the recently used first. Off leaves them out even when `modes` names `files`. |

## LauncherDrunConfig {#launcher-drun-config}

drun (application) mode settings.

| Field | Description |
|---|---|
| `categories` | Only show apps within these categories (empty = all). |
| `exclude-categories` | Hide apps within these categories. |
| `match-fields` | Desktop-entry fields fed to the matcher. |
| `display-format` | Row template; `[..]` renders only when its placeholders are non-empty. |
| `show-actions` | Expose desktop-file actions as extra rows. |
| `url-launcher` | Command opening `Type=Link` entries ("" = the built-in opener). |

## LauncherDrunField {#launcher-drun-field}

Desktop-entry fields searched by drun (rofi `-drun-match-fields`).

| Value | Meaning |
|---|---|
| `"name"` | Localized Name. |
| `"generic"` | GenericName. |
| `"exec"` | Exec command line. |
| `"categories"` | Categories list. |
| `"comment"` | Comment. |
| `"keywords"` | Keywords list. |

## LauncherEmojiConfig {#launcher-emoji-config}

How emoji are offered.

| Field | Description |
|---|---|
| `skin-tone` | The skin tone of person and hand emoji. Picking a tone from an emoji's actions makes it the new default. |

## LauncherFallback {#launcher-fallback}

A way to search elsewhere that ends the search panel's list.

| Value | Meaning |
|---|---|
| `"web"` | Search the web with `web-engine`. |
| `"quicklinks"` | Search with each quick link whose URL takes `{query}`. |
| `"files"` | Search the file index, the list narrowed to files. |
| `"mail"` | Search lys-mail, the list narrowed to mail. |
| `"scripts"` | Run each script command that takes an argument with the query. |
| `"ai"` | Ask AI the query. |

## LauncherFileSort {#launcher-file-sort}

File sorting in the file browser (rofi filebrowser `sorting-method`).

| Value | Meaning |
|---|---|
| `"name"` | By file name. |
| `"mtime"` | By modification time. |
| `"atime"` | By access time. |
| `"ctime"` | By creation time. |

## LauncherFilebrowserConfig {#launcher-filebrowser-config}

file browser mode settings.

| Field | Description |
|---|---|
| `directory` | Start directory ("" = home). |
| `sorting-method` | File ordering. |
| `directories-first` | List directories before files. |
| `show-hidden` | Show hidden files. |
| `command` | Command opening the picked file ("" = the built-in opener). |

## LauncherFocusProfile {#launcher-focus-profile}

What a Focus session blocks: the apps whose windows it hides and whose
launches it refuses, and the notifications it still shows.

| Field | Description |
|---|---|
| `name` | Name shown and typed after the length: `focus 45m deep work`. |
| `block-apps` | Apps blocked, by app id or desktop id (`slack`, `org.telegram.desktop`); `*` matches any run of characters. |
| `allow-apps` | Apps whose notifications still pop up, by app name or desktop id; `*` matches any run of characters. |
| `allow-people` | People whose messages still pop up, matched against a notification's summary, where chat apps name the sender; `*` matches any run of characters. |

## LauncherHistoryConfig {#launcher-history-config}

Launch history / frecency settings.

| Field | Description |
|---|---|
| `enable` | Record launches and rank frequently used entries first. |
| `max-size` | Maximum remembered entries per mode. |

## LauncherHotkey {#launcher-hotkey}

A row of the search panel a key runs.

| Field | Description |
|---|---|
| `row` | The row it runs, as `<source>/<row>`. |
| `title` | The row's title when the hotkey was set, as Settings lists it. |

## LauncherLocation {#launcher-location}

Launcher surface position (rofi `-location` 0-8 grid).

| Value | Meaning |
|---|---|
| `"center"` | Centered (rofi location 0). |
| `"north-west"` | Top-left (1). |
| `"north"` | Top edge (2). |
| `"north-east"` | Top-right (3). |
| `"east"` | Right edge (4). |
| `"south-east"` | Bottom-right (5). |
| `"south"` | Bottom edge (6). |
| `"south-west"` | Bottom-left (7). |
| `"west"` | Left edge (8). |

## LauncherMatching {#launcher-matching}

Matching method (rofi `-matching`).

| Value | Meaning |
|---|---|
| `"normal"` | Tokenized substring matching. |
| `"regex"` | Regular expression. |
| `"glob"` | Glob patterns per token. |
| `"fuzzy"` | fzf-style fuzzy matching. |
| `"prefix"` | Tokenized prefix matching. |

## LauncherProviderType {#launcher-provider-type}

The protocol an AI provider speaks.

| Value | Meaning |
|---|---|
| `"anthropic"` | Anthropic's Messages API. |
| `"openai"` | OpenAI's Responses API; its Chat Completions API at a base-url of your own. |
| `"gemini"` | Google's Gemini Interactions API. |
| `"bedrock"` | Amazon Bedrock's Converse API. |
| `"azure"` | Azure OpenAI: the Responses API, and Chat Completions for the models that have no other. |
| `"vertex"` | Google's Vertex AI: Gemini, and the Claude models it offers. It is asked with the application default credentials of Google Cloud. |
| `"openai-compat"` | An OpenAI-compatible Chat Completions endpoint. |
| `"ollama"` | A local Ollama server. |
| `"lmstudio"` | A local LM Studio server. |
| `"llamacpp"` | A local llama.cpp server. |
| `"litellm"` | A LiteLLM proxy. |
| `"omlx"` | A local oMLX server. |

## LauncherQuicklink {#launcher-quicklink}

A link in the search panel.

| Field | Description |
|---|---|
| `name` | Name shown and searched. |
| `url` | URL to open, with `{query}` where a query goes if it takes one. |
| `keyword` | Word that leads a query for this link: `gh` makes `gh rust` search it. |
| `icon` | Icon name or file (empty is a link icon). |

## LauncherRunConfig {#launcher-run-config}

run (command) mode settings.

| Field | Description |
|---|---|
| `run-command` | Plain accept template (`{cmd}`). |
| `shell-command` | Run-in-terminal template (`{terminal}`, `{cmd}`). |
| `list-command` | Extra command whose stdout lines add entries. |

## LauncherSearchConfig {#launcher-search-config}

The search panel: one ranked list over apps, windows, files and more.

| Field | Description |
|---|---|
| `providers` | What the list searches, and what it leaves out by omission. |
| `web-engine` | Web search fallback: the engine's name, shown on the row. |
| `web-url` | Web search fallback: the URL, with `{query}` where the search goes. |
| `fallbacks` | What the list ends with to search elsewhere, in this order: every one when nothing else matches or the query is long, else the first. |
| `file-roots` | Directories the file index walks (`~` allowed), for the search panel and combi's file search. Empty indexes the home directory. |
| `file-exclude` | Directory names the file index skips, on top of hidden ones, those a folder's `.hidden` file lists and the built-in list (`node_modules`, `vendor`, `target`, ...). |
| `content-roots` | Directories whose files are also found by their text (`file-contents`), each one of `file-roots` or inside one. None is read unless named here. |
| `commands-dir` | Directory of script commands. Empty uses `launcher/commands` in the config directory. |
| `currency-rates` | Fetch the European Central Bank's daily reference rates (at most once a day, cached) for currency answers such as `100 usd in eur`. |
| `previews` | Show the side pane for files, snippets, windows and clipboard entries, in the search panel and the window and clipboard modes. |
| `quicklinks` | Links to open by name or keyword. |
| `snippets` | Text to paste or copy by name, keyword or folder, its placeholders filled as it is used. |
| `spelling-languages` | The installed Hunspell dictionaries `spell` checks against, by name (`en_US`). Empty takes those of the session's languages. |
| `translate` | The translation server `tr de hello` asks, on Enter only. |
| `ai` | AI providers, saved AI commands and tool calling. |
| `focus-profiles` | What a Focus session blocks and lets through, one profile per kind of work (`focus 45m deep work`); a session without a profile named takes the first. |
| `aliases` | Words that put a row first when typed exactly, each set from the row's actions panel (**Set Alias…**). |
| `favourites` | Rows listed first, in this order, before anything is typed, each pinned from the row's actions panel (**Add to Favourites**), as `<source>/<row>`. |
| `hotkeys` | Rows a key runs from anywhere, without the panel open, each added from the row's actions panel (**Set Hotkey…**) and its key recorded in Settings, which binds it in lys-wm as `global dev.stubbe.lys.shell:<source>/<row>`. |

## LauncherSearchProvider {#launcher-search-provider}

A source of rows in the search panel.

| Value | Meaning |
|---|---|
| `"apps"` | Desktop entries, with their actions. |
| `"focused-app"` | What the app in front when the panel opened offers, before anything is typed: its desktop actions, its tray menu and its window's actions, those picked with it in front first. |
| `"windows"` | Open windows to jump to, move, float, fullscreen, minimize and restore. |
| `"window-positions"` | Put the focused window on a half, quarter or third, center or maximize it, or move it to the next display. On lys-wm, also Save Layout and Restore Layout. |
| `"workspaces"` | Workspaces to switch to: `ws 3`, or a workspace's name; empty ones only when named. |
| `"files"` | Recent files and the file index. |
| `"file-contents"` | From three typed letters, the files under `content-roots` whose text holds every word typed, the lines that matched in the preview. |
| `"screenshot-text"` | From three typed letters, the screenshots whose text, read once by OCR in the background, holds every word typed. |
| `"contacts"` | People of lys-contacts and those mail was with: write to them, copy their addresses and phone numbers, show their mail. |
| `"mail"` | Messages lys-mail holds, its unread mail, and writing mail in lys-mail-client. |
| `"calendar"` | The events of the coming days by title, location and attendees, and `event lunch with Ana friday 12:30` for a new one. A call about to start is suggested before anything is typed. |
| `"calculator"` | Inline arithmetic, unit and currency conversion, times across time zones and date arithmetic. |
| `"weather"` | `weather` for the weather module's location, or `weather berlin`, from its provider, asked only on Enter or once the query rests. |
| `"world-clock"` | `time` shows the zones the world clock's format names. |
| `"system"` | Lock, switch user, suspend, log out, reboot, shut down. |
| `"system-info"` | `system`, `cpu`, `memory`, `disk` or `uptime` shows the machine's load, with the processes using the most to end. |
| `"compositor"` | lys-wm's overview and zoom. |
| `"keybindings"` | The compositor's keybindings, found by chord or action: Enter runs the action. |
| `"settings"` | Pages of lys-settings. |
| `"clipboard"` | The clipboard history. |
| `"clipboard-actions"` | What to do with the newest clipboard entry, before anything is typed: open a link or a path, write to an address, call a number, or convert a color or a date. |
| `"emoji"` | The emoji table. |
| `"characters"` | Every character Unicode names: arrows, maths, currency signs, box drawing. |
| `"vault"` | The Bitwarden vault. |
| `"passwords"` | The logins of the Secret Service's login collection: copy the password or the username. |
| `"verification-codes"` | The Bitwarden vault's verification codes, copied with the seconds they have left. |
| `"password-generator"` | The Bitwarden password generator's presets: copy a fresh password or passphrase. |
| `"bitwarden-send"` | Send text or a file with Bitwarden Send and copy its link. |
| `"links"` | Quick links and snippets, a snippet's placeholders filled as it is pasted or copied. |
| `"browser-bookmarks"` | Bookmarks of the installed browsers (Firefox and Chromium families). |
| `"browser-history"` | The most visited pages in the installed browsers' history. |
| `"browser-tabs"` | The open tabs of Firefox- and Chromium-family browsers: show the browser, copy the URL or open it in another browser. |
| `"quick-toggles"` | Do not disturb, and `dnd 1h` or `dnd until 17:00` for a time; Wi-Fi, Bluetooth, Airplane Mode and the audio output. |
| `"audio"` | The microphone to use and its mute, `vol 40` and `vol` for the output volume, and each playing app's volume and mute. |
| `"keyboard-layouts"` | Each configured keyboard layout, to switch to. |
| `"caffeinate"` | Keeping the screen awake through the idle-inhibit module's inhibitor: on, off, `for 30m` or `until 17:00`. |
| `"brightness"` | `bright 60` and `bright` for the focused output's brightness, and the keyboard backlight's levels. |
| `"night-light"` | The night light on or off, and `night 4000k` for its temperature. |
| `"displays"` | Each display, with Scale…, Rotate…, Turn Off or On, and on lys-wm Mirror to… and Make Primary. A change reverts unless you keep it. |
| `"appearance"` | Light or dark appearance, and the theme presets and accent colors, written to the config as lys-settings writes them. |
| `"power"` | lys-power's power profiles, Charge to Full Once and the charge limit. |
| `"battery"` | The battery's charge, time left, health and the apps using the most energy, and the last sleep's report. |
| `"wifi"` | Visible and saved Wi-Fi networks to join, asking a new network's password in the panel; Disconnect and Forget. |
| `"vpn"` | NetworkManager's VPN profiles, each connected or disconnected by name. |
| `"bluetooth"` | Paired Bluetooth devices with their battery, connected or disconnected by name; Forget and Trust. |
| `"ip-address"` | Copy IP Address: the local address, or the public one, fetched only when chosen. |
| `"notifications"` | The notification history by app, summary and body, newest first: its actions, Copy Text, Dismiss and Clear All. |
| `"tray"` | Tray apps' menu entries, `App › Submenu › Entry`, and each tray item's Activate and Secondary Activate. |
| `"drives"` | Removable drives and phones: Open in Files, Mount, Unmount and Eject, naming what holds a busy drive. |
| `"trash"` | Empty Trash, asking first, and Open Trash. |
| `"projects"` | Git projects under the file roots: open in the terminal or the editor, in Files, or copy the path. |
| `"encoding"` | `base64`, `url` and `hex` encoded and decoded, and `jwt` shown unverified. |
| `"hashes"` | `sha256` and `md5` of the typed text, and of a file from its actions. |
| `"generators"` | `uuid` and `password` generated fresh and copied. |
| `"timestamps"` | A Unix time or an ISO date, each shown as the other in UTC and the local zone. |
| `"colors"` | `#ff8800`, `rgb(…)` and `oklch(…)` converted, with a swatch and the contrast against the theme's background. |
| `"text-transforms"` | Case, JSON and line transforms of the query or the clipboard's newest text. |
| `"spelling"` | `spell speling` suggests corrections from the installed Hunspell dictionaries of `spelling-languages`: Enter copies one. |
| `"dictionary"` | `define word` shows the word's definitions from the installed dictd and StarDict dictionaries; nothing is fetched. |
| `"translate"` | `tr de hello` translates through the `translate` server, the text sent only on Enter. |
| `"ai"` | AI chats, searchable by their text, each opened to continue or deleted. |
| `"ai-commands"` | Saved AI commands, run on the selection or the clipboard and optionally given an argument. |
| `"selection"` | What `lysctl launcher -show selection` offers for the primary selection: text, a link, an address, a path or files. |
| `"timers"` | `timer 10m tea`, `stopwatch`, `remind 17:00 call` and `remind tomorrow 9:00 call bank`, each ending in a notification, and the running ones to cancel; reminders outlive a restart. |
| `"todos"` | Your open todos, found by their words: Enter checks one off, and `todo call the bank tomorrow 9:00` adds one. |
| `"agents"` | The sessions of your agents, found by their title and project: Enter opens one, and `agent water the plants` begins one. |
| `"notes"` | Markdown notes: `note …` saves one, and the notes are searched by their text, each laid out in the preview and opened in a floating window to edit in place. |
| `"focus"` | Focus sessions: `focus 45m` or `focus until 12:00` turns on do not disturb and hides and blocks a profile's apps until it ends, and End Focus stops it early. |
| `"calculator-history"` | The calculator's answers copied or pasted, to copy again or calculate on. |
| `"media"` | Play, pause and skip on the active media player. |
| `"capture"` | Screenshots, screen recording (with the microphone or the webcam), saving the instant replay, and the color picker. |
| `"captures"` | The newest screenshots and recordings, with their thumbnails: copy, open, reveal, send by mail or delete them. |
| `"processes"` | A list of your running processes to end one. |
| `"user-services"` | The session's systemd user services, failed ones first: start, stop, restart, or show the log of one. |
| `"scripts"` | Script commands from the commands directory. |
| `"shell"` | `>command` runs a shell command. |
| `"web"` | The fallbacks that end the list, `fallbacks`. |

## LauncherSkinTone {#launcher-skin-tone}

A skin tone for person and hand emoji.

| Value | Meaning |
|---|---|
| `"none"` | The default yellow. |
| `"light"` | Light skin tone. |
| `"medium-light"` | Medium-light skin tone. |
| `"medium"` | Medium skin tone. |
| `"medium-dark"` | Medium-dark skin tone. |
| `"dark"` | Dark skin tone. |

## LauncherSnippet {#launcher-snippet}

A text to paste by name. Its placeholders are `{clipboard}`, `{date}`,
`{time}`, `{uuid}`, `{cursor}` and `{argument:name}`, which asks for one.
A date takes a format and an offset:

```yaml
launcher: {search: {snippets: [{name: Due, keyword: due, text: "{argument:name}: due {date:%Y-%m-%d +14d}{cursor}"}]}}
```

| Field | Description |
|---|---|
| `name` | Name shown and searched. |
| `text` | The text Enter pastes into the window the panel leaves focused. |
| `keyword` | Extra word it is found by. |
| `folder` | The folder it is filed under, shown beside it and searched. |

## LauncherSorting {#launcher-sorting}

Result sorting method (rofi `-sorting-method`).

| Value | Meaning |
|---|---|
| `"levenshtein"` | Levenshtein distance to the query (rofi "normal"). |
| `"fzf"` | fzf match-quality score. |

## LauncherSshConfig {#launcher-ssh-config}

ssh mode settings.

| Field | Description |
|---|---|
| `client` | SSH client binary. |
| `command` | Connect template (`{terminal}`, `{ssh-client}`, `{host}`). |
| `parse-hosts` | Include hosts from `/etc/hosts`. |
| `parse-known-hosts` | Include hosts from `~/.ssh/known_hosts`. |

## LauncherTranslateConfig {#launcher-translate-config}

The LibreTranslate server the search panel translates through. Nothing
is sent until a translation is asked for with Enter.

| Field | Description |
|---|---|
| `url` | The server's address: `https://`, or `http://` for a server on this machine. Empty leaves translation off. |
| `api-key` | The server's API key, empty for a server that asks for none. Supports `${NAME}` syntax to reference environment variables from `.*.env` files in the config directory. |

## LauncherWindowConfig {#launcher-window-config}

window switcher mode settings.

| Field | Description |
|---|---|
| `format` | Row template. |
| `match-fields` | Window fields fed to the matcher. |
| `hide-active` | Hide the currently focused window from the list. |
| `close-on-delete` | Shift-delete closes the selected window. |

## LauncherWindowField {#launcher-window-field}

Window fields searched by window mode (rofi `-window-match-fields`).

| Value | Meaning |
|---|---|
| `"title"` | Window title. |
| `"class"` | Application class/app-id. |
| `"name"` | Window name. |
| `"role"` | Window role. |
| `"desktop"` | Workspace/desktop name. |

## Layer {#layer}

Layer-shell layer a window is placed on, from furthest back to furthest front.

| Value | Meaning |
|---|---|
| `"background"` | Below everything else, used for wallpapers and ambient surfaces. |
| `"bottom"` | Behind regular application windows. |
| `"top"` | Above regular application windows. |
| `"overlay"` | Above everything, including fullscreen application windows. |

## Location {#location}

Bar position on screen.

| Value | Meaning |
|---|---|
| `"top"` | Top edge of the screen. |
| `"bottom"` | Bottom edge of the screen. |
| `"left"` | Left edge of the screen. |
| `"right"` | Right edge of the screen. |

## LockBackground {#lock-background}

How the lock screen background is rendered.

| Value | Meaning |
|---|---|
| `"color"` | Solid color fill (`background-color`). |
| `"image"` | A specific image file (`background-image`). |
| `"wallpaper"` | Reuse the current desktop wallpaper. |

## LockBlur {#lock-blur}

Lock background blur in pixels, 0 for none.

Number in `[0, 1000]`.

Serialises as `uint32`.

## LockEvent {#lock-event}

What the lock screen says of the next event.

| Value | Meaning |
|---|---|
| `"nothing"` | No event. |
| `"time"` | When it starts, and no more. |
| `"time-and-title"` | When it starts and its title. |

## LockdownConfig {#lockdown-config}

Features no app may use while set.

| Field | Description |
|---|---|
| `disable-printing` | Refuse printing. |
| `disable-save-to-disk` | Refuse saving files through the file chooser. |
| `disable-application-handlers` | Refuse opening URIs and files in other applications. |
| `disable-location` | Refuse location access. |
| `disable-camera` | Refuse camera access. |
| `disable-microphone` | Refuse microphone access. |
| `disable-sound-output` | Refuse sound output. |

## LoginGreeterConfig {#login-greeter-config}

Greeter mode: the login screen before login, as the display manager.

| Field | Description |
|---|---|
| `show-user-list` | Show clickable avatars for the machine's login users. |
| `show-power-buttons` | Show the shutdown/reboot buttons at the bottom of the screen. |
| `match-cursor` | Show the cursor of the last user's session: the one it recorded with `lys-login record-cursor`, else the one its dotfiles name. cursor-theme and cursor-size then apply only where neither says. |
| `cursor-theme` | Xcursor theme used on the login screen (empty = system default). |
| `cursor-size` | Logical cursor size on the login screen. Scaled automatically per display, so HiDPI outputs get a matching high-resolution cursor. |
| `screen-reader` | Screen reader the accessibility menu and Super+Alt+S start: a program on the PATH or an absolute path. Its row is hidden when it is not installed. |
| `fingerprint` | Log in with an enrolled fingerprint or the password, whichever comes first. A password also opens the login keyring; a fingerprint does not. |

## LoginLockConfig {#login-lock-config}

Lock mode: the login screen locking the session via `ext-session-lock-v1`.

The session locks on any of these:

```sh
lysctl session lock
loginctl lock-session
```

| Field | Description |
|---|---|
| `enabled` | Let lys-shell handle session locking. When off, an external locker (e.g. hyprlock) is responsible: `lysctl session lock` is refused, and logind's `Lock` signal and `lock-on-start` start no lock screen. |
| `external-confirms` | With `enabled` off: your locker sets logind's `LockedHint` once it has locked, and `idle.lock-before-sleep` waits for it, five seconds at most. Leave this off for a locker that does not. |
| `lock-on-start` | Lock the session as soon as the shell starts, for a machine that logs in by itself. |
| `grace-period-ms` | Grace window after locking during which the screen unlocks without a password (milliseconds, `0` = always require the password). |
| `blank-timeout-ms` | Black out the lock screen after this idle time, in milliseconds. 0 for never. Any key brings it back. To turn the display off, use `idle.screen-off`. |
| `pam-service` | PAM service that checks the password of the unlock. The default, `lys-shell`, is the service lys-login's packages install and its NixOS module declares; name another `/etc/pam.d` entry to use that instead. |
| `show-media` | Show the track a media player is playing, with play/pause and next, under the clock. Only a player's local cover art is shown. |
| `show-battery` | Show the battery's charge in the top right corner. Absent on a machine without a battery. |
| `fingerprint` | Accept an enrolled fingerprint (fprintd) alongside the password: whichever succeeds first unlocks, and a fingerprint that does not match counts as a failed attempt. Nothing changes without fprintd or an enrolled finger. |
| `show-switch-user` | Offer "Switch user" under the password when the machine has more than one account. This session keeps running, locked. |
| `next-event` | What the lock screen says of the next event of the day. Whoever passes your screen reads it, so it is off. The title of a private event never shows. |

## MailAccount {#mail-account}

One lys-mail account the mail module counts, by the id lys-mail's
accounts file gives it.

The dropdown shows each account under the name lys-mail has for it, with
the unread messages of its folders; the bar shows their sum.

### Example

```yaml
modules: {mail: {accounts: [{id: work, folders: [INBOX, Lists], provider: gmail}]}}
```

| Field | Description |
|---|---|
| `id` | The account's id in lys-mail's accounts file. |
| `folders` | Folders whose unread messages are counted. |
| `provider` | Provider, selecting the default brand icon. |
| `icon` | Optional icon override. Empty uses the provider's default icon. |

## MailProvider {#mail-provider}

Mail provider, which picks the default brand icon for an account.

| Value | Meaning |
|---|---|
| `"generic"` | Generic mailbox; uses the plain mail glyph. |
| `"gmail"` | Gmail. |
| `"outlook"` | Microsoft Outlook. |
| `"icloud"` | Apple iCloud Mail. |
| `"proton"` | Proton Mail. |
| `"fastmail"` | Fastmail. |
| `"yahoo"` | Yahoo Mail. |

## MatugenScheme {#matugen-scheme}

Matugen color scheme type.

| Value | Meaning |
|---|---|
| `"content"` | Adapts to image content. |
| `"expressive"` | Bold, dramatic palette. |
| `"fidelity"` | Stays close to source colors. |
| `"fruit-salad"` | Playful multi-color palette. |
| `"monochrome"` | Single-hue grayscale palette. |
| `"neutral"` | Muted, understated palette. |
| `"rainbow"` | Broad hue spread. |
| `"tonal-spot"` | Balanced Material You default. |
| `"vibrant"` | High-saturation palette. |

## MediaIconType {#media-icon-type}

Icon display mode for the media module.

| Value | Meaning |
|---|---|
| `"default"` | Static icon from icon-name field. |
| `"application"` | Dynamic icon from media player's desktop entry, falling back to icon-name. |
| `"spinning-disc"` | Spinning disc icon that animates during playback. Uses slightly more CPU. |
| `"application-mapped"` | Maps player to icon via glob patterns, with built-in mappings for common players. |

## ModuleRef {#module-ref}

Reference to a module, optionally with a custom CSS class.

### Examples

```yaml
# Plain module (just the name)
left: [clock]

# Module with custom CSS class
left:
  - {module: clock, class: primary-clock}
```

## Monitor {#monitor}

An output connector name (`DP-1`).

String.

## MonitorWallpaperConfig {#monitor-wallpaper-config}

Per-monitor wallpaper configuration.

| Field | Description |
|---|---|
| `name` | Monitor name (e.g., "HDMI-1", "DP-1"). |
| `fit-mode` | Image scaling mode for this monitor. |
| `wallpaper` | Wallpaper image path for this monitor. |

## NapLevel {#nap-level}

How hard an app naps while the user cannot see it.

| Value | Meaning |
|---|---|
| `"default"` | Lower CPU and I/O weight and coalesced timers while it is unseen and silent. |
| `"never"` | Never naps. |
| `"efficiency-cores"` | Naps by default, and runs on the efficiency cores alone while it does. |
| `"frozen"` | Naps by default, and is frozen while it does on battery power. |

## NetInterface {#net-interface}

A network interface name (`wlan0`).

String.

## NightlightHours {#nightlight-hours}

The custom night: `from` and `to` as `HH:MM`.

| Field | Description |
|---|---|
| `from` | When the filter turns on, as HH:MM. |
| `to` | When the filter turns off, as HH:MM: the next day when not after `from`. |

## NightlightSchedule {#nightlight-schedule}

What the night light's schedule follows.

| Value | Meaning |
|---|---|
| `"sunset-to-sunrise"` | From sunset to sunrise, following the sun at `location`. |
| `"custom"` | From `custom-hours.from` to `custom-hours.to`. |

## NightlightTransition {#nightlight-transition}

Night light transition length in whole minutes, 0 for an instant switch.

Number in `[0, 120]`.

Serialises as `uint32`.

## NormalizedF64 {#normalized-f64}

Floating-point value clamped to 0.0-1.0.

Number in `[0.0, 1.0]`.

Serialises as `double`.

## NotificationDndConfig {#notification-dnd-config}

Do-not-disturb rules: what still pops up while it is on, and what turns
it on by itself. Notifications held back still reach the history.

| Field | Description |
|---|---|
| `allow-critical` | Critical notifications (a low battery, a failed backup, an alarm) pop up even in do-not-disturb. |
| `allow-apps` | App-name or desktop-entry globs whose notifications pop up even in do-not-disturb. Supports `*` and `?`. |
| `schedule` | When do-not-disturb turns itself on, in the local time zone. A window whose `to` is not after its `from` ends the next day. Switching it by hand holds until the window ends. |
| `while-sharing` | Turn do-not-disturb on while the screen is shared or recorded. |
| `while-fullscreen` | Turn do-not-disturb on while a window is fullscreen. |

## NotificationHistoryMemory {#notification-history-memory}

Notifications kept in memory.

Number in `[10, 1000]`.

Serialises as `uint32`.

## NotificationHistoryStored {#notification-history-stored}

Notifications kept on disk.

Number in `[1000, 1000000]`.

Serialises as `uint32`.

## NotificationSounds {#notification-sounds}

Notification sound mode.

| Value | Meaning |
|---|---|
| `"off"` | No notification plays a sound. |
| `"critical"` | Critical notifications play a sound. |
| `"all"` | Every notification plays a sound. |

## Numbering {#numbering}

How workspace numbers are displayed.

| Value | Meaning |
|---|---|
| `"absolute"` | Show actual Hyprland workspace IDs (1, 2, 3, 4, 5, 6...). |
| `"relative"` | Show numbers relative to monitor's starting workspace. If monitor has workspaces 4, 5, 6 assigned, they display as 1, 2, 3. Useful when keybinds use per-monitor numbering (Shift+1 for ws 4, etc.). |

## OsdMedia {#osd-media}

Track changes of the active media player that show the now-playing OSD.

| Value | Meaning |
|---|---|
| `"requested"` | Only changes the user asked for: a media key or `lysctl media next\|previous`. |
| `"always"` | Every track change, the player advancing through a playlist included. |
| `"never"` | Never show the now-playing OSD. |

## OsdMonitor {#osd-monitor}

"primary" (lys-wm's primary_output, else the first output) or a monitor connector name (e.g. "DP-1")

String.

## OsdTextAlign {#osd-text-align}

Horizontal alignment of OSD toast/toggle content.

| Value | Meaning |
|---|---|
| `"start"` | Align content to the start (left in LTR layouts). |
| `"center"` | Center content horizontally. |
| `"end"` | Align content to the end (right in LTR layouts). |

## PaletteConfig {#palette-config}

Color palette configuration for the active theme.

| Field | Description |
|---|---|
| `bg` | Base background color (darkest). |
| `surface` | Card and sidebar background. |
| `elevated` | Raised element background. |
| `fg` | Primary text color. |
| `fg-muted` | Secondary text color. |
| `primary` | Accent color for interactive elements. |
| `red` | Red semantic color. |
| `yellow` | Yellow semantic color. |
| `green` | Green semantic color. |
| `blue` | Blue semantic color. |

## PamService {#pam-service}

A PAM service name, a file under `/etc/pam.d`.

String.

## PassphraseWords {#passphrase-words}

A generated passphrase's number of words, 3-20.

Number in `[3, 20]`.

Serialises as `uint32`.

## PasswordCharset {#password-charset}

A class of characters a generated password draws from.

| Value | Meaning |
|---|---|
| `"lowercase"` | Lowercase letters, a-z. |
| `"uppercase"` | Uppercase letters, A-Z. |
| `"digits"` | Digits, 0-9. |
| `"symbols"` | The symbols `!@#$%^&*`. |

## PasswordCharsets {#password-charsets}

The character classes a generated password draws from, at least one
of `lowercase`, `uppercase`, `digits` and `symbols` (`!@#$%^&*`).
Every class listed appears in the password at least once.

See the schema for valid values.

## PasswordLength {#password-length}

A generated password's length in characters, 5-128.

Number in `[5, 128]`.

Serialises as `uint32`.

## Percentage {#percentage}

Percentage value clamped to 0-100.

Number in `[0, 100]`.

Serialises as `uint8`.

## PixelLength {#pixel-length}

Absolute length in pixels (e.g. "400px").

String matching `^[0-9]+(\.[0-9]+)?px$`.

## Place {#place}

A place: `name` as shown, `latitude` and `longitude` in decimal degrees.

| Field | Description |
|---|---|
| `name` | The place's name as shown, such as the city; left out for a position set by hand. |
| `latitude` | Latitude in decimal degrees, north positive, from -90 to 90. |
| `longitude` | Longitude in decimal degrees, east positive, from -180 to 180. |

## PopupCloseBehavior {#popup-close-behavior}

Behavior when the close button is clicked on a popup card.

| Value | Meaning |
|---|---|
| `"dismiss"` | Hide the popup; notification stays in history. |
| `"remove"` | Remove the notification entirely. |

## PopupMonitor {#popup-monitor}

"primary" (lys-wm's primary_output, else the first output) or a monitor connector name (e.g. "DP-1")

String.

## PopupStack {#popup-stack}

| Value | Meaning |
|---|---|
| `"per-app"` | Popups from the same app share a stack. |
| `"all"` | Every popup shares one stack. |
| `"off"` | Every popup is a card of its own. |

## PortalScreenCastConfig {#portal-screen-cast-config}

Persistent screen-sharing reminders.

| Field | Description |
|---|---|
| `reminder-days` | Days an app may keep sharing your screen without asking, after you allowed it to, before its next share asks again whether to keep allowing it. 0 never asks again. |

## Program {#program}

A program name on the path, or its path.

String.

## PywalContrast {#pywal-contrast}

Pywal contrast ratio clamped to 1.0-21.0 (WCAG range).

Number in `[1.0, 21.0]`.

Serialises as `double`.

## RecorderFormat {#recorder-format}

Container format / codec preset for recordings.

| Value | Meaning |
|---|---|
| `"mp4"` | H.264 in an MP4 container. |
| `"mkv"` | H.264 in a Matroska container. |

## RecorderReplayConfig {#recorder-replay-config}

Keep the last `seconds` of the screen in memory, and save them when
something happened:

```sh
lysctl capture replay on
lysctl capture save-replay
```

| Field | Description |
|---|---|
| `enable` | Arm the instant replay at start and whenever this is switched on. |
| `seconds` | Seconds a save writes, plus at most one 2 s keyframe interval. |
| `output` | Output captured: `focused` (when armed) or a name such as `DP-1`. |

## ReplayOutput {#replay-output}

An output connector name (`DP-1`), or `focused` for the output holding the focused window.

String.

## ReplaySeconds {#replay-seconds}

Seconds of instant replay, clamped to 5-600.

Number in `[5, 600]`.

Serialises as `uint32`.

## RestartDelay {#restart-delay}

Restart delay in milliseconds, clamped to >= 1.

Number `>= 1`.

Serialises as `uint64`.

## RestartPolicy {#restart-policy}

Restart behavior for watch-mode custom modules.

| Value | Meaning |
|---|---|
| `"never"` | Never restart after exit. |
| `"on-exit"` | Restart after any exit code (success or failure). |
| `"on-failure"` | Restart only after non-zero exit codes or signal termination. |

## RoundingLevel {#rounding-level}

Global rounding preference for UI components.

| Value | Meaning |
|---|---|
| `"default"` | The toolkit's own rounding (lys-ui's corner radius). |
| `"none"` | Sharp corners (no rounding). |
| `"sm"` | Subtle rounding. |
| `"md"` | Moderate rounding. |
| `"lg"` | Pronounced rounding. |
| `"full"` | Pill shape (fully rounded ends). |

## ScaleFactor {#scale-factor}

Scale multiplier clamped to 0.25-3.0.

Number in `[0.25, 3.0]`.

Serialises as `float`.

## ScreenPosition {#screen-position}

Screen position: a corner, or the middle of an edge.

| Value | Meaning |
|---|---|
| `"top-left"` | Top-left corner. |
| `"top-center"` | Top-center edge. |
| `"top-right"` | Top-right corner. |
| `"bottom-left"` | Bottom-left corner. |
| `"bottom-center"` | Bottom-center edge. |
| `"bottom-right"` | Bottom-right corner. |
| `"center-left"` | Center-left edge. |
| `"center-right"` | Center-right edge. |

## ScreenshotCorner {#screenshot-corner}

Screen corner for the screenshot thumbnail.

| Value | Meaning |
|---|---|
| `"top-left"` | Top-left corner. |
| `"top-right"` | Top-right corner. |
| `"bottom-right"` | Bottom-right corner. |
| `"bottom-left"` | Bottom-left corner. |

## ScreenshotFilename {#screenshot-filename}

A strftime pattern (`Screenshot_%Y-%m-%d.png`) that may hold `{counter}` once, which numbers the files 1, 2, 3 and on.

String.

## Secret {#secret}

A secret, or `${NAME}` to read it from the environment.

String.

## ServiceURL {#service-u-r-l}

The address of a service: https, or http on this machine. Empty for none.

String.

## SessionAction {#session-action}

One action the dashboard session actions

| Value | Meaning |
|---|---|
| `"lock"` | Lock the session |
| `"log-out"` | Logout of the current session |
| `"suspend"` | Suspend the machine |
| `"reboot"` | Reboot the machine |
| `"power-off"` | Power off the machine |

## ShadowPreset {#shadow-preset}

Shadow style for the bar.

| Value | Meaning |
|---|---|
| `"none"` | No shadow. |
| `"drop"` | Directional shadow opposite the anchor edge. |
| `"floating"` | All-around shadow. |

## SharePickerPage {#share-picker-page}

Page shown when the screen-share picker opens.

| Value | Meaning |
|---|---|
| `"windows"` | Per-window previews. |
| `"outputs"` | Per-output (monitor) previews. |
| `"region"` | Region selection on the shell's region overlay. |

## SignedNormalizedF64 {#signed-normalized-f64}

Floating-point value clamped to -1.0 to 1.0.

Number in `[-1.0, 1.0]`.

Serialises as `double`.

## Size {#size}

Size as a scale multiplier (number) or absolute pixels (e.g. "24px")

Number `>= 0.0`.

String matching `^[0-9]+(\.[0-9]+)?px$`.

## SleepAction {#sleep-action}

A sleep logind offers, named as its HandleLidSwitch and IdleAction name it.

| Value | Meaning |
|---|---|
| `"auto"` | Suspend, then hibernate where logind allows it without asking, else suspend. |
| `"suspend"` | Suspend to RAM. |
| `"hibernate"` | Hibernate to disk. |
| `"hybrid-sleep"` | Suspend to RAM and disk at once; a power loss resumes from disk. |
| `"suspend-then-hibernate"` | Suspend, then hibernate after logind's HibernateDelaySec. |

## StackingOrder {#stacking-order}

Order in which popups are stacked on screen.

| Value | Meaning |
|---|---|
| `"newest-first"` | Newest notifications appear closest to the configured position. |
| `"oldest-first"` | Oldest notifications appear closest to the configured position. |

## StateColors {#state-colors}

Per-state color overrides for a custom module.

Values are keyed in `color-map` by the JSON output's `alt` field, mirroring
`icon-map`. Any field left unset falls back to the module's static color of
the same name. Use the `"default"` key as a fallback state.

| Field | Description |
|---|---|
| `icon-color` | Icon foreground color for this state. |
| `icon-bg-color` | Icon container background color for this state. |
| `label-color` | Label text color for this state. |
| `button-bg-color` | Button background color for this state. |
| `border-color` | Border color for this state. |

## StorageMountPoint {#storage-mount-point}

Storage mount targets accepted by `mount-point`.

Supports a single string for backwards compatibility or an array of paths.

String.

## StrftimeFormat {#strftime-format}

A strftime pattern (`%H:%M`).

String.

## SurfaceAnimation {#surface-animation}

Per-surface enter/exit animation override. Any field left unset falls back
to the global `[animations]` enter/exit, then to `transition`/`duration-ms`.

| Field | Description |
|---|---|
| `enter` | Enter transition for this surface. Unset → global `enter`, then `transition`. |
| `exit` | Exit transition for this surface. Unset → global `exit`, then `transition`. |
| `enter-duration-ms` | Enter duration in ms. Unset → global `enter-duration-ms`, then `duration-ms`. |
| `exit-duration-ms` | Exit duration in ms. Unset → global `exit-duration-ms`, then `duration-ms`. |

## TempSensor {#temp-sensor}

A temperature sensor label as `sensors` prints it.

String.

## TemperatureUnit {#temperature-unit}

Temperature unit for display.

| Value | Meaning |
|---|---|
| `"metric"` | Celsius (metric). |
| `"imperial"` | Fahrenheit (imperial). |
| `"region"` | The unit of the session's region: Fahrenheit where it measures in US customary units, Celsius elsewhere. |

## ThemeProvider {#theme-provider}

Source of color palette values.

Dynamic providers (Matugen, Pywal, Wallust, Wallpaper) inject palette tokens at runtime.

| Value | Meaning |
|---|---|
| `"lys-shell"` | Static theming using lys-shell's built-in palettes. |
| `"matugen"` | Dynamic theming via Matugen. |
| `"pywal"` | Dynamic theming via Pywal. |
| `"wallust"` | Dynamic theming via Wallust. |
| `"wallpaper"` | Dynamic Material You theming computed from the wallpaper by lys-shell itself, no external tool. |

## ThresholdEntry {#threshold-entry}

A threshold entry that maps a numeric value range to color overrides.

At least one of `above` or `below` must be set. When both are set,
both conditions must be satisfied (AND logic).

### YAML Example

```yaml
# under thresholds
cpu:
- {above: 70, icon-color: status-warning, label-color: status-warning}
- {above: 90, icon-color: status-error, label-color: status-error}
```

| Field | Description |
|---|---|
| `above` | Activate when metric value >= this threshold. |
| `below` | Activate when metric value <= this threshold. |
| `icon-color` | Override icon color when threshold is active. |
| `label-color` | Override label color when threshold is active. |
| `icon-bg-color` | Override icon background color when threshold is active. |
| `button-bg-color` | Override button background color when threshold is active. |
| `border-color` | Override border color when threshold is active. |

## TimeFormat {#time-format}

Time display format.

| Value | Meaning |
|---|---|
| `"12h"` | 12-hour format with AM/PM (e.g., "6:30 AM"). |
| `"24h"` | 24-hour format (e.g., "06:30"). |
| `"region"` | The clock of the session's region: 12-hour where its time format is, 24-hour elsewhere. |

## TimeZone {#time-zone}

A time zone by its name in the tz database, such as `Europe/London`, or
empty for none.

String.

## ToastPreset {#toast-preset}

A reusable toast preset, triggerable by id with `lysctl widget toast --preset <id>`.

A toast you can show by name. The command can replace its text and icon:

```sh
lysctl widget toast --preset saved
lysctl widget toast "Saved twice" --preset saved --icon ld-check-symbolic
```

### Example

```yaml
osd: {presets: [{id: saved, label: Saved, icon: ld-check-symbolic}]}

# Fire it: lysctl widget toast --preset saved
# With a progress bar: lysctl widget toast --preset saved --percentage 80
```

| Field | Description |
|---|---|
| `id` | Unique identifier. Trigger with `lysctl widget toast --preset <id>`. |
| `label` | Toast text. An explicit label on the command line overrides this. |
| `icon` | Symbolic icon name shown beside the text. |

## TrayItemOverride {#tray-item-override}

Custom icon and color override for tray items matching a pattern.

| Field | Description |
|---|---|
| `name` | Glob pattern to match against item ID or title. |
| `icon` | Custom icon name (symbolic icon). |
| `color` | Custom icon color. |

## UrgencyBarThreshold {#urgency-bar-threshold}

Minimum urgency level that shows a colored urgency bar on popup cards.

All urgency levels at or above the threshold display the bar.
For example, `Normal` shows bars on both normal and critical popups.

| Value | Meaning |
|---|---|
| `"low"` | Show urgency bars on all popups. |
| `"normal"` | Show urgency bars on normal and critical popups. |
| `"critical"` | Show urgency bars on critical popups only. |
| `"none"` | Never show urgency bars. |

## UrgentMode {#urgent-mode}

Where the urgent pulse animation is applied.

| Value | Meaning |
|---|---|
| `"workspace"` | Pulse the entire workspace. |
| `"application"` | Pulse only the app icon(s) belonging to the urgent window. Falls back to `workspace` when app icons are disabled. |

## UserSessionConfig {#user-session-config}

Settings for the user session in the dashboard
### Examples

```yaml
modules: {dashboard: {user-session: {actions: [lock, log-out, reboot, power-off]}}}
```

| Field | Description |
|---|---|
| `actions` | Session actions to show on dashboard |

## VpnShow {#vpn-show}

Whether a VPN marks the network module's icon.

| Value | Meaning |
|---|---|
| `"auto"` | Mark the connection icon while a VPN connects or is connected. |
| `"never"` | Never mark it; the dropdown still lists VPNs. |

## WallpaperWidget {#wallpaper-widget}

A widget on the wallpaper.

| Value | Meaning |
|---|---|
| `"agenda"` | The events of today that are not over. |
| `"todos"` | The todos for today and those that are late. |
| `"note"` | The note chosen for the wallpaper. |

## WallpaperWidgetsConfig {#wallpaper-widgets-config}

Your day on the wallpaper, under the windows: a click checks a todo off,
joins a call, or opens Calendar or the note.

| Field | Description |
|---|---|
| `show` | The widgets that show, the first one on top. Empty shows none. |
| `note` | The note that the `note` widget shows, as Notes names its file. Choose it in the launcher (Show on Wallpaper) or in Settings; the widget shows nothing until then. |
| `position` | Where on the screen they lie. |
| `monitors` | Outputs that show them, by connector name (e.g. `"DP-1"`), or `"*"` for every output. |

## WallustBackend {#wallust-backend}

Wallust image sampling backend.

| Value | Meaning |
|---|---|
| `"full"` | Reads every pixel. |
| `"resized"` | Resizes image before sampling. |
| `"wal"` | Uses ImageMagick convert (pywal method). |
| `"thumb"` | Fixed 512x512 thumbnail. |
| `"fastresize"` | SIMD-accelerated resize. |
| `"kmeans"` | K-means clustering. |

## WallustColorspace {#wallust-colorspace}

Wallust color space for dominant color selection.

| Value | Meaning |
|---|---|
| `"lab"` | CIELAB perceptual color space. |
| `"labmixed"` | LAB with mixing for sparse images. |
| `"lch"` | Cylindrical LAB (hue/chroma/lightness). |
| `"lchmixed"` | LCH with mixing. |
| `"lchansi"` | LCH mapped to ANSI color ordering. |

## WallustPalette {#wallust-palette}

Wallust palette mode.

| Value | Meaning |
|---|---|
| `"dark16"` | 8 dark colors with 16-color trick. |
| `"dark"` | 8 dark colors, dark background and light contrast. |
| `"darkcomp"` | Dark with complementary counterparts. |
| `"darkcomp16"` | Dark complementary with 16-color trick. |
| `"harddark"` | Dark with hard hue colors. |
| `"harddark16"` | Hard dark with 16-color trick. |
| `"harddarkcomp"` | Hard dark complementary variant. |
| `"harddarkcomp16"` | Hard dark complementary with 16-color trick. |
| `"light"` | Light background, dark foreground. |
| `"light16"` | Light with 16-color trick. |
| `"lightcomp"` | Light with complementary colors. |
| `"lightcomp16"` | Light complementary with 16-color trick. |
| `"softdark"` | Lightest colors with dark background. |
| `"softdark16"` | Soft dark with 16-color trick. |
| `"softdarkcomp"` | Soft dark complementary variant. |
| `"softdarkcomp16"` | Soft dark complementary with 16-color trick. |
| `"softlight"` | Light with soft pastel colors. |
| `"softlight16"` | Soft light with 16-color trick. |
| `"softlightcomp"` | Soft light with complementary colors. |
| `"softlightcomp16"` | Soft light complementary with 16-color trick. |
| `"ansidark"` | ANSI-ordered dark palette for LS_COLORS. |
| `"ansidark16"` | ANSI dark with 16-color trick. |

## WeatherProvider {#weather-provider}

Weather data provider selection.

| Value | Meaning |
|---|---|
| `"open-meteo"` | Open-Meteo (no API key required). |
| `"visual-crossing"` | Visual Crossing (requires API key). |
| `"weather-api"` | WeatherAPI.com (requires API key). |

## WeekStart {#week-start}

Which day appears in the first column of the calendar dropdown.

| Value | Meaning |
|---|---|
| `"auto"` | Week starts where the time locale (LC_TIME) starts it (default). |
| `"monday"` | Week starts on Monday. |
| `"tuesday"` | Week starts on Tuesday. |
| `"wednesday"` | Week starts on Wednesday. |
| `"thursday"` | Week starts on Thursday. |
| `"friday"` | Week starts on Friday. |
| `"saturday"` | Week starts on Saturday. |
| `"sunday"` | Week starts on Sunday. |

## Weekday {#weekday}

Day of the week.

| Value | Meaning |
|---|---|
| `"mon"` | Monday. |
| `"tue"` | Tuesday. |
| `"wed"` | Wednesday. |
| `"thu"` | Thursday. |
| `"fri"` | Friday. |
| `"sat"` | Saturday. |
| `"sun"` | Sunday. |

## WindowScope {#window-scope}

Which outputs' windows the module lists.

| Value | Meaning |
|---|---|
| `"output"` | Only the windows on the bar's own output. |
| `"all"` | The windows on every output. |

## WorkHours {#work-hours}

The working day: `from` and `to` as `HH:MM`.

| Field | Description |
|---|---|
| `from` | When work begins, as HH:MM. |
| `to` | When work ends, as HH:MM: later than `from`. |

## WorkspaceClickAction {#workspace-click-action}

Click/scroll action: focus:this | focus:next | focus:previous | focus:last | dropdown:NAME | shell command | empty for none

String.

## WorkspaceMap {#workspace-map}

Per-workspace icon, label and color overrides, keyed by the workspace's
name, its number, or on Hyprland its id (negative for special
workspaces) and on mango its tag index. Workspaces not in the map follow
`display-mode`.

### Examples

```yaml
# under modules.workspaces.workspace-map
"1": {label: Web, icon: ld-globe-symbolic, color: "#4a90d9"}
terminal: {icon: ld-terminal-symbolic}
"-99": {icon: ld-layers-symbolic}
```

## WorkspaceStyle {#workspace-style}

Per-workspace styling override.

| Field | Description |
|---|---|
| `icon` | Custom icon for this workspace. When set, the icon is shown regardless of the module's `display-mode`, so a row can mix labeled workspaces with icon-only ones (e.g. `[1][2][icon]`). |
| `color` | Custom background color for this workspace when active. |
| `label` | Text shown instead of the workspace's name or index. |


</div>
