### lysctl capture

capture-summary = Screenshots, recordings, and the text and colors on the screen
capture-service-screenshots = the screenshot service
capture-service-recorder = the recorder
capture-saved-as = It is saved, copied and announced as the settings say.
capture-replay-word = replay
capture-label-recorded = Recorded
capture-label-replay = Replay
capture-label-replay-memory = Replay memory
capture-error-no-focused-window = no window that can be reached has the focus
capture-error-no-window = no window { $window }
capture-error-shows-unreached = this can show a window that is not to be reached

## region
capture-region = Take a screenshot of a region that is dragged, or of a window that is clicked, and print its file
capture-region-help = { capture-saved-as } Escape cancels it, which ends the command with status { $status }.

## screen
capture-screen = Take a screenshot of every output side by side, and print its file

## output
capture-output = Take a screenshot of an output, and print its file
capture-output-output = The name of the output, the focused one when left out

## window
capture-window = Take a screenshot of a window, and print its file
capture-window-window = The ID of the window, the focused one when left out

## text
capture-text = Copy the text in a region that is dragged, and print it

## qr
capture-qr = Read the QR code in a region that is dragged, and print what it says
capture-qr-help = A notification offers to copy it, and to open a link.

## color
capture-color = Pick a color on the screen, and print it
capture-color-help = Tab goes on to the next format. Escape cancels it, which ends the command with status { $status }.
capture-color-format = The format to start in, instead of the one of the settings or the last one used
capture-color-copy = Copy the color as well
capture-color-no-loupe = Show a crosshair instead of the magnifier
capture-color-example-1 = pick one as oklch(...) and copy it

## status
capture-status = Show what is recorded, and the instant replay

## watch
capture-watch = Print what is recorded and the state of the instant replay, now and when they change

## start
capture-start = Record the screen, and print the file once the recording has begun
capture-start-help = What to record is picked first, unless the settings name it. Closing that ends the command with status { $status }.

## stop
capture-stop = Stop the recording, and print the file once it is finished

## toggle
capture-toggle = Stop the recording, or start one if there is none, and print its file

## pause
capture-pause = Pause the recording

## resume
capture-resume = Go on with a paused recording

## replay
capture-replay = Print, set or toggle the instant replay
capture-replay-help = While it is on, the last seconds of an output are kept in memory, for save-replay to write to a file.
capture-replay-state = Whether to keep the last seconds, instead of printing it

## save-replay
capture-save-replay = Write the last seconds that the instant replay kept to a file, and print it
