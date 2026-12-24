### Portal Dialogs

portal-unnamed-app = An application
portal-allow = Allow
portal-allow-once = Allow once
portal-allow-chat = Always for this chat
portal-tool-title = Allow { $tool }?
portal-permission = Permission
portal-deny = Deny
portal-cancel = Cancel

## Authentication
portal-auth-title = Authentication Required
portal-auth-submit = Authenticate
portal-auth-detail = { $label }: { $value }

## Account information
portal-account-title = Share account information?
portal-account-reason = An application is requesting your name and avatar.
portal-account-share = Share
portal-account-choose-picture = Choose picture…
portal-account-remove-picture = Remove picture

## Passwords
portal-password = Password
portal-password-repeat = Repeat the password
portal-password-wrong = The password was wrong. Try again.
portal-password-empty = Enter a password.
portal-password-mismatch = The passwords do not match.
portal-password-unlock = Unlock
portal-password-continue = Continue

## Wallpaper
portal-wallpaper-title = Set as wallpaper?
portal-wallpaper-set = Set wallpaper

## USB devices
portal-usb-title = Allow access to USB devices?
portal-usb-body = The app can use the devices you leave checked until you revoke it.
portal-usb-read-only = { $device } — read only
portal-usb-read-write = { $device } — read and write

## Launchers
portal-install-title = Install “{ $name }”?
portal-install-title-unnamed = Install launcher?
portal-install-target = Opens { $address }
portal-install = Install

## Applications
portal-open-title = Open With
portal-open-target = Choose an application to open “{ $target }”.
portal-open-search = Search applications…
portal-open-always = Always use for this file type
portal-open = Open

## Global shortcuts
portal-shortcuts-title = Global shortcuts
portal-shortcuts-allow = Allow global shortcuts?
portal-shortcuts-in-background = They work while the app is in the background.
portal-shortcuts-unidentified = This app could not be identified, so they last only until it closes this session.
portal-shortcuts-none = This app has no shortcuts bound.
portal-shortcuts-config-keys = Their keys are set in your compositor’s binds.
portal-shortcuts-config-bind = Bind in your compositor
portal-shortcuts-line = • { $shortcut }: { $keys }
portal-shortcuts-used-here = { $shortcut } already uses { $keys }
portal-shortcuts-used = Another shortcut already uses { $keys }.
portal-shortcuts-refused = { $keys } cannot be a global shortcut.
portal-shortcuts-unknown-key = { $keys } is not a key a shortcut can use.
portal-shortcuts-save = Save
portal-shortcuts-done = Done
portal-shortcuts-close = Close

## Remote control and input capture
portal-device-keyboard = your keyboard
portal-device-pointer = your pointer
portal-device-touchscreen = your touchscreen
# { $items } are one or more phrases with commas between them, { $last } the last one
portal-phrases = { $items } and { $last }
portal-remote-title = Allow remote control?
# { $asks } lists the next three
portal-remote-asks = It asks { $asks }.
portal-remote-control = to control { $devices }
portal-remote-screen = to see your screen
portal-remote-clipboard = to use your clipboard
portal-remote-nothing = It asks for a remote desktop session with no devices.
portal-capture-title = Allow input capture?
portal-capture-body = It asks to take { $devices } whenever the pointer pushes past a screen edge, to use them on another computer. Super+Escape takes them back.

## Screenshot
portal-screenshot-title = Take a screenshot
portal-screenshot-subtitle = Choose what to capture.
portal-screenshot-take = Take Screenshot
portal-screenshot-grab = Grab
portal-screenshot-screen = Whole screen
portal-screenshot-window = A window
portal-screenshot-area = An area
portal-screenshot-pointer = Show the pointer

## Virtual display
portal-virtual-title = Add a virtual display?
portal-virtual-body = It wants to add a virtual display: your desktop extends onto a new screen that only it shows, and windows can be moved there.
portal-virtual-add = Add Display

## The app’s key in the vault
portal-secret-title = Keep this app’s key in Bitwarden?
portal-secret-body = The key encrypts the passwords this app saves. In your Bitwarden vault it survives reinstalling and is the same on every computer you use the vault on. A copy stays in this computer’s keyring either way.
portal-secret-keep = Keep in the vault
portal-secret-local = Only on this computer

## Background
portal-background-title = { $app } is running in the background
portal-background-body = It has no open window. Allow it to keep running?
portal-background-forbid = Forbid

## Reminder of a shared screen
portal-reminder-title = { $app } can share your screen without asking
portal-reminder-body = { $days ->
    [one] You allowed it a day ago. Keep allowing it?
   *[other] You allowed it { $days } days ago. Keep allowing it?
}
portal-reminder-keep = Keep
portal-reminder-revoke = Revoke
portal-reminder-settings = Open Settings

## Inhibitors
portal-inhibit-reason = Application requested
