### lysctl session

session-summary = Locking the session, logging out, and suspending or turning off the machine
session-service = the session
session-service-login-manager = the login manager
session-error-no-sleep = logind has no sleep called { $value }

## lock
session-lock = Lock the session, and return once it is locked
session-lock-help = It fails, and the session is not locked, while login.lock.enabled is off or when the compositor refuses the lock.

## logout
session-logout = Log out of the session
session-logout-help = lys-wm exits when it runs. Otherwise logind ends the session of the caller, or the graphical one when the caller has none.
session-logout-confirm = Log out and close every app of the session?

## suspend
session-suspend = Suspend the machine, or hibernate it
session-suspend-help = { $auto } suspends, and hibernates later where logind allows that without asking. The way the idle policy and the power menu sleep is idle.suspend-action.
session-suspend-how = How to sleep
session-suspend-example-1 = write the memory to disk and turn off

## reboot
session-reboot = Restart the machine
session-reboot-confirm = Restart the machine and close every app?

## shutdown
session-shutdown = Turn the machine off
session-shutdown-confirm = Turn the machine off and close every app?
