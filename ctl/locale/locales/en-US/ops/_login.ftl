### lysctl login

login-summary = The login screen, and switching to another user
login-service-display-manager = the display manager
login-service-lock-screen = the lock screen
login-error-run = run { $program } { $mode }

## switch-user
login-switch-user = Lock the sessions that run and show the login screen for another user
login-switch-user-help = Only root and the users with a session started from the login screen may.

## apply-config
login-apply-config = Change the login screen to the login settings of a file
login-apply-config-help = The file holds a login table, or its keys at the top level. It answers with the file the change was written to. Without a session started from the login screen, polkit asks for an administrator. Where greetd runs the login screen, root changes it with { $program } apply-config.
login-apply-config-file = The YAML file
login-apply-config-example-1 = show what greeter.yaml sets on the next login screen

## record-cursor
login-record-cursor = Have the next login screen show the cursor of this session
login-record-cursor-help = It reads XCURSOR_THEME, and XCURSOR_SIZE or HYPRCURSOR_SIZE. { $shell } does this as it starts.
login-record-cursor-none = The session names no cursor, so nothing was recorded

## check-pam
login-check-pam = Check that the lock screen can unlock you through a PAM service
login-check-pam-help = It asks for no password and counts no failed attempt. It fails with the reason when the service cannot.
login-check-pam-service = The PAM service
login-check-pam-example-1 = check the service before login.lock.pam-service names it
