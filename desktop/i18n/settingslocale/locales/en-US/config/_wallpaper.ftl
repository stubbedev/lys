### lys-shell Configuration - Wallpaper Settings

## Wallpaper

settings-wallpaper-wallpaper = Wallpaper Image
    .description = A single image file to use on all monitors (leave empty for cycling / per-monitor)

settings-wallpaper-fit-mode = Scaling
    .description = How the wallpaper is scaled to the screen (fill, fit, center, stretch)

## Cycling

settings-wallpaper-cycling-directory = Cycling Directory
    .description = Folder of images to cycle through; set it to enable cycling, leave empty to disable

settings-wallpaper-cycling-options = Cycling Options
    .description = Order, interval, and multi-monitor behavior while cycling

settings-wallpaper-cycling-mode = Cycling Mode
    .description = Wallpaper cycling order (sequential or shuffle)

settings-wallpaper-cycling-interval-minutes = Cycling Interval
    .description = Time between wallpaper changes in minutes

settings-wallpaper-cycling-same-image = Same Image On All Monitors
    .description = Show the same cycling wallpaper on all monitors (only affects shuffle mode)

settings-wallpaper-picker-directories = Picker Directories
    .description = Folders the wallpaper picker lists images from (empty: the cycling directory and Pictures/Wallpapers)

settings-wallpaper-oled-dim = Dim OLED Screens On Battery
    .description = Darken the wallpaper on OLED screens while on battery, where dark pixels draw less power

settings-wallpaper-monitors = Monitor Wallpapers
    .description = Per-monitor wallpaper assignments


## FitMode variants
enum-fit-mode-fill = Fill
enum-fit-mode-fit = Fit
enum-fit-mode-center = Center
enum-fit-mode-stretch = Stretch

## CyclingMode variants
enum-cycling-mode-sequential = Sequential
enum-cycling-mode-shuffle = Shuffle

## Widgets

settings-wallpaper-widgets-show = Widgets
    .description = Your day on the wallpaper, under the windows

settings-wallpaper-widgets-note = Note
    .description = The note that the Note widget shows

settings-wallpaper-widgets-position = Position
    .description = Where on the screen the widgets lie

settings-wallpaper-widgets-monitors = Monitors
    .description = The monitors whose wallpaper has the widgets

enum-wallpaper-widget-agenda = Agenda
enum-wallpaper-widget-todos = Todos
enum-wallpaper-widget-note = Note
