package portal

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/fileuri"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/shell/service/filechooseripc"
	"github.com/stubbedev/lys/shell/service/printipc"
	"github.com/stubbedev/lys/shell/service/screenshotipc"
	"github.com/stubbedev/lys/shell/service/sharepickeripc"
)

// Answer is how a dialog was answered.
type Answer struct {
	Accepted bool `json:"accepted"`
	// Chosen is what was picked in a dialog that offers a choice.
	Chosen []string `json:"chosen"`
}

func (a Answer) view() op.Document {
	switch {
	case !a.Accepted:
		return op.Answer(op.Text("declined"))
	case len(a.Chosen) == 0:
		return op.Answer(op.Text("accepted"))
	}
	lines := make(op.Document, len(a.Chosen))
	for i, chosen := range a.Chosen {
		lines[i] = op.Line{op.Text(chosen)}
	}
	return lines
}

func accepted(yes bool, err error) (Answer, error) {
	return Answer{Accepted: yes, Chosen: []string{}}, err
}

// chose is the answer of a dialog in which nothing chosen is a cancel.
func chose(chosen ...string) Answer {
	if len(chosen) == 0 || chosen[0] == "" {
		return Answer{Chosen: []string{}}
	}
	return Answer{Accepted: true, Chosen: chosen}
}

// nobody is the app a preview is shown for.
var nobody portaldialogs.Caller

type preview struct {
	dialog string
	// image marks a dialog about an image.
	image bool
	show  func(ctx context.Context, d dialogs, image op.File) (Answer, error)
}

func previews() []preview {
	return []preview{
		{dialog: "access", show: showAccess},
		{dialog: "account", show: showAccount},
		{dialog: "app-chooser", show: showAppChooser},
		{dialog: "authenticate", show: showAuthenticate},
		{dialog: "color", show: showColor},
		{dialog: "install-launcher", show: showInstallLauncher},
		{dialog: "open-file", show: opening(filechooseripc.OpenRequest{Title: "Preview: Open File"})},
		{dialog: "open-files", show: opening(filechooseripc.OpenRequest{Title: "Preview: Open Files", Multiple: true})},
		{dialog: "open-folder", show: opening(filechooseripc.OpenRequest{Title: "Preview: Open Folder", Directory: true})},
		{dialog: "open-folders", show: opening(filechooseripc.OpenRequest{Title: "Preview: Open Folders", Directory: true, Multiple: true})},
		{dialog: "print", show: showPrint},
		{dialog: "save-file", show: showSaveFile},
		{dialog: "screenshot", show: showScreenshot},
		{dialog: "share-source", show: sharing(sharepickeripc.Request{Sources: sharepickeripc.AllSources})},
		{dialog: "share-sources", show: sharing(sharepickeripc.Request{Sources: sharepickeripc.AllSources, Multiple: true})},
		{dialog: "wallpaper", image: true, show: showWallpaper},
	}
}

// dialog is the name of a preview.
type dialog string

func (dialog) Values() []string {
	all := previews()
	names := make([]string, len(all))
	for i, p := range all {
		names[i] = p.dialog
	}
	return names
}

func (d dialog) preview() preview {
	all := previews()
	return all[slices.IndexFunc(all, func(p preview) bool { return p.dialog == string(d) })]
}

type showParams struct {
	Dialog dialog
	Image  op.File
}

func showDialog(on op.Service[dialogs]) op.Operation {
	return op.New(on, op.Spec[dialogs, showParams, Answer]{
		Verb: "show-dialog", Effect: op.Write,
		Summary: "Show a dialog of the portal, as an app that asks for it does",
		Help: "Nothing comes of the answer, but that it is printed: no app gets a file, a screen or a permission. " +
			"It is for trying a theme, or for working on the dialogs.",
		Examples: []op.Example{
			{Args: "open-files", Does: "show the dialog that opens files"},
			{Args: "wallpaper --image ~/lake.jpg", Does: "show the one that an app sets the wallpaper with"},
		},
		WaitsForUser: true,
		Params: func(p *showParams) []op.Param {
			return []op.Param{
				op.Arg("dialog", &p.Dialog, "The dialog to show"),
				op.Flag("image", &p.Image, "The image in the wallpaper dialog"),
			}
		},
		Run: func(ctx context.Context, d dialogs, p showParams) (Answer, error) {
			chosen := p.Dialog.preview()
			if p.Image != "" && !chosen.image {
				return Answer{}, op.Errorf(op.Misused, "the %s dialog shows no image", p.Dialog)
			}
			answer, err := chosen.show(ctx, d, p.Image)
			if errors.Is(err, dbusx.ErrCancelled) {
				return accepted(false, nil)
			}
			return answer, err
		},
		View: Answer.view,
	})
}

func opening(r filechooseripc.OpenRequest) func(context.Context, dialogs, op.File) (Answer, error) {
	return func(ctx context.Context, d dialogs, _ op.File) (Answer, error) {
		opened, err := d.files.Open(ctx, nobody, r)
		return chose(opened.URIs...), err
	}
}

func showSaveFile(ctx context.Context, d dialogs, _ op.File) (Answer, error) {
	saved, err := d.files.Save(ctx, nobody, filechooseripc.SaveRequest{Title: "Preview: Save File", CurrentName: "untitled.txt"})
	return chose(saved.URIs...), err
}

func sharing(r sharepickeripc.Request) func(context.Context, dialogs, op.File) (Answer, error) {
	return func(ctx context.Context, d dialogs, _ op.File) (Answer, error) {
		selection, err := d.sources.Pick(ctx, nobody, r)
		return chose(selection), err
	}
}

func showPrint(ctx context.Context, d dialogs, _ op.File) (Answer, error) {
	granted, _, _, _, err := d.printer.Prepare(ctx, nobody, printipc.PrepareRequest{Title: "Preview: Print"}) //nolint:dogsled // a preview prints nothing with them
	return accepted(granted, err)
}

func showScreenshot(ctx context.Context, d dialogs, _ op.File) (Answer, error) {
	file, err := d.screen.CapturePrivate(ctx, nobody, screenshotipc.PrivateShot{Mode: config.ScreenshotRegion})
	return chose(file), err
}

func showColor(ctx context.Context, d dialogs, _ op.File) (Answer, error) {
	c, err := d.screen.PickColor(ctx, nobody)
	return chose(fmt.Sprintf("rgb(%.3f, %.3f, %.3f)", c.R, c.G, c.B)), err
}

func showAccess(ctx context.Context, d dialogs, _ op.File) (Answer, error) {
	granted, _, err := d.prompts.Access(ctx, nobody, portaldialogs.AccessRequest{
		Title:      "Preview: Access",
		Subtitle:   "An application is requesting access",
		Body:       "This is a preview of the generic access prompt.",
		GrantLabel: "Allow",
		DenyLabel:  "Deny",
		Icon:       symbolic.KeyRound,
	})
	return accepted(granted, err)
}

func showAccount(ctx context.Context, d dialogs, _ op.File) (Answer, error) {
	shared, _, err := d.prompts.Account(ctx, nobody, "This is a preview of the account-sharing consent prompt.",
		portaldialogs.AccountInfo{Name: "Preview User"})
	return accepted(shared, err)
}

func showAppChooser(ctx context.Context, d dialogs, _ op.File) (Answer, error) {
	app, err := d.prompts.ChooseApplication(ctx, nobody, portaldialogs.ChooserRequest{ContentType: mediatype.Text})
	return chose(app), err
}

func showInstallLauncher(ctx context.Context, d dialogs, _ op.File) (Answer, error) {
	approved, _, err := d.prompts.ConfirmInstall(ctx, nobody, portaldialogs.LauncherRequest{Name: "Preview Launcher", EditableName: true})
	return accepted(approved, err)
}

func showWallpaper(ctx context.Context, d dialogs, image op.File) (Answer, error) {
	uri := ""
	if image != "" {
		uri = fileuri.FromPath(string(image))
	}
	return accepted(d.prompts.ConfirmWallpaper(ctx, nobody, uri))
}

// authentication is one prompt as lys-polkit asks it, with two identities
// to pick from.
func authentication() portaldialogs.AuthRequest {
	return portaldialogs.AuthRequest{
		Message:    "Preview: authentication is needed to run a program as the super user",
		Icon:       symbolic.ShieldCheck,
		Details:    []portaldialogs.AuthDetail{{Label: "Program", Value: "/usr/bin/true"}},
		Identities: []portaldialogs.AuthIdentity{{UID: 0, Name: "root"}, {UID: 1000, Name: "Preview User"}},
		Notes:      []portaldialogs.AuthNote{{Text: "This is a preview; nothing is authenticated."}},
		Prompt:     "Password:",
	}
}

// authenticationHandle is the request the authentication is shown for,
// which stays on screen until it is dismissed.
const authenticationHandle = "/dev/stubbe/lys/preview/authenticate"

// showAuthenticate never returns the password.
func showAuthenticate(ctx context.Context, d dialogs, _ op.File) (Answer, error) {
	reply, err := d.prompts.Authenticate(ctx, portaldialogs.Caller{Handle: authenticationHandle}, authentication())
	err = errors.Join(err, d.prompts.Dismiss(context.WithoutCancel(ctx), authenticationHandle))
	switch reply := reply.(type) {
	case portaldialogs.AuthAnswer:
		return accepted(true, err)
	case portaldialogs.AuthSwitch:
		return chose("uid " + strconv.FormatUint(uint64(reply.UID), 10)), err
	}
	return accepted(false, err)
}
