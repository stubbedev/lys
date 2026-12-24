launcher-section-positions = Window Positions
launcher-position-left-half = Left Half
launcher-position-right-half = Right Half
launcher-position-top-half = Top Half
launcher-position-bottom-half = Bottom Half
launcher-position-top-left-quarter = Top Left Quarter
launcher-position-top-right-quarter = Top Right Quarter
launcher-position-bottom-left-quarter = Bottom Left Quarter
launcher-position-bottom-right-quarter = Bottom Right Quarter
launcher-position-left-third = Left Third
launcher-position-center-third = Center Third
launcher-position-right-third = Right Third
launcher-position-left-two-thirds = Left Two Thirds
launcher-position-right-two-thirds = Right Two Thirds
launcher-position-center = Center
launcher-position-almost-maximize = Almost Maximize
launcher-position-maximize = Maximize
launcher-position-next-display = Next Display
launcher-position-restore = Restore Position
launcher-position-keywords = window position move snap tile half third quarter
launcher-position-subtitle = Focused window
launcher-position-no-window = No window has the focus
launcher-action-move-window = Move Window
launcher-layout-save = Save Layout
launcher-layout-restore = Restore Layout
launcher-layout-save-subtitle = The workspaces, their windows and apps
launcher-layout-restore-subtitle = Open and arrange the saved workspaces
launcher-layout-keywords = window layout workspaces save restore arrange apps
launcher-layout-nothing-to-save = No window with an app to save
launcher-layout-saved = Saved { $windows ->
    [one] 1 window
   *[other] { $windows } windows
} on { $workspaces ->
    [one] 1 workspace
   *[other] { $workspaces } workspaces
}
launcher-layout-unnamed = { $windows ->
    [one] 1 window without an app left out
   *[other] { $windows } windows without an app left out
}
launcher-layout-none = No layout is saved
launcher-layout-unreadable = The saved layout cannot be read
launcher-layout-no-output = No display to restore the layout on
launcher-layout-wm-gone = lys-wm stopped during the restore
launcher-layout-placed = Placed { $windows ->
    [one] 1 window
   *[other] { $windows } windows
}
launcher-layout-launched = Opened { $apps }
launcher-layout-moved = { $workspaces ->
    [one] 1 workspace
   *[other] { $workspaces } workspaces
} of { $from } moved to { $to }
launcher-layout-app-not-installed = { $app } is not installed
launcher-layout-app-late = { $app } did not open { $windows ->
    [one] 1 window
   *[other] { $windows } windows
} in time
launcher-layout-app-left-out = { $windows ->
    [one] 1 window
   *[other] { $windows } windows
} of { $app } not restored
launcher-layout-workspace-refused = Workspace { $workspace } not laid out
