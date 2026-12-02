### lys-shell Configuration - Notifications Module

## Notifications Module Configuration

settings-modules-notifications-enabled = Enabled
    .description = Enable the notifications service and module

settings-modules-notifications-icon-name = Default Icon
    .description = Icon shown when no notifications

settings-modules-notifications-icon-unread = Unread Icon
    .description = Icon shown when notifications exist

settings-modules-notifications-icon-dnd = DND Icon
    .description = Icon shown when Do Not Disturb is active

settings-modules-notifications-border-show = Show Border
    .description = Display border around button

settings-modules-notifications-border-color = Border Color
    .description = Border color token

settings-modules-notifications-icon-show = Show Icon
    .description = Display module icon

settings-modules-notifications-tooltip = Show Tooltip
    .description = Show the module's state in a tooltip on hover

settings-modules-notifications-icon-color = Icon Color
    .description = Icon foreground color

settings-modules-notifications-icon-bg-color = Icon Background
    .description = Icon container background color

settings-modules-notifications-label = Label
    .description = When the label shows beside the icon: always, on hover, or never

settings-modules-notifications-label-color = Label Color
    .description = Label text color

settings-modules-notifications-label-max-length = Label Max Length
    .description = Characters the label shows before it is cut short; 0 never cuts it

settings-modules-notifications-button-bg-color = Button Background
    .description = Button background color

settings-modules-notifications-middle-click = Middle Click
    .description = Shell command on middle click

settings-modules-notifications-scroll-up = Scroll Up
    .description = Shell command on scroll up

settings-modules-notifications-scroll-down = Scroll Down
    .description = Shell command on scroll down

settings-modules-notifications-left-click = Left Click
    .description = Action on left click

settings-modules-notifications-right-click = Right Click
    .description = Action on right click

settings-modules-notifications-popup-shadow = Popup Shadow
    .description = Draw a shadow behind notification popups

settings-modules-notifications-thresholds = Thresholds
    .description = Color thresholds that change based on value levels


## PopupPosition variants

## StackingOrder variants
enum-stacking-order-newest-first = Newest First
enum-stacking-order-oldest-first = Oldest First

## PopupStack variants
enum-popup-stack-per-app = Per App
enum-popup-stack-all = All
enum-popup-stack-off = Off

## PopupCloseBehavior variants
enum-popup-close-behavior-dismiss = Dismiss
enum-popup-close-behavior-remove = Remove

## UrgencyBarThreshold variants
enum-urgency-bar-threshold-low = Low
enum-urgency-bar-threshold-normal = Normal
enum-urgency-bar-threshold-critical = Critical
enum-urgency-bar-threshold-none = None

## IconSource variants
enum-icon-source-automatic = Automatic
enum-icon-source-mapped = Mapped
enum-icon-source-application = Application

## NotificationSounds variants
enum-notification-sounds-off = Off
enum-notification-sounds-critical = Critical Only
enum-notification-sounds-all = All

## Do Not Disturb and Focus

settings-modules-notifications-dnd-allow-critical = Allow critical
    .description = Critical notifications, such as a low battery or an alarm, pop up even in do-not-disturb

settings-modules-notifications-dnd-allow-apps = Allowed apps
    .description = App names or desktop entries, with * and ? globs, whose notifications pop up even in do-not-disturb

settings-modules-notifications-dnd-schedule = Schedule
    .description = Times of the week do-not-disturb turns itself on; a window ending before it starts runs past midnight

settings-modules-notifications-dnd-while-sharing = While sharing the screen
    .description = Turn do-not-disturb on while the screen is shared or recorded

settings-modules-notifications-dnd-while-fullscreen = While fullscreen
    .description = Turn do-not-disturb on while a window is fullscreen
