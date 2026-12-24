package imapsync

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/stubbedev/lys/mail/account"
	"github.com/stubbedev/lys/mail/imapsync/imaptest"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailtest"
	"github.com/stubbedev/lys/mail/store"
	"github.com/stubbedev/lys/mail/third_party/goimap"
)

func TestAMoveNamesTheMessagesWhereTheyLandedSoItCanBeUndone(t *testing.T) {
	srv := imaptest.Start(t, "Archive", "Trash", "Lists")
	admin := srv.Admin()
	for i := 1; i <= 3; i++ {
		imaptest.Append(t, admin, account.Inbox, imaptest.RFC822(fmt.Sprintf("m%d", i), fmt.Sprintf("%d@x", i), "", "body"))
	}
	f := newFixture(t, srv, testAccount(), password(mailtest.Password), fastBackoff)
	f.start(t)
	f.events.online(t)
	ctx := context.Background()
	imaptest.Append(t, admin, "Archive", imaptest.RFC822("arrived", "new@x", "", "body"))
	moved, err := f.engine.Move(ctx, byUID(t, f, account.Inbox)[:2], ToRole(mailapi.RoleArchive))
	if err != nil {
		t.Fatal(err)
	}
	if len(moved) != 2 || moved[0].From != account.Inbox || moved[1].From != account.Inbox {
		t.Fatalf("moved %+v", moved)
	}
	if got := f.subjects(t, "Archive"); !slices.Equal(got, []string{"arrived", "m1", "m2"}) {
		t.Fatalf("the stored archive holds %q", got)
	}
	if got := f.subjects(t, account.Inbox); !slices.Equal(got, []string{"m3"}) {
		t.Fatalf("the stored inbox holds %q", got)
	}
	seen := f.events.waitFor(t, "new mail in the archive", func(ev event) bool { return ev.kind == "new" && ev.folder == "Archive" })
	news := seen[len(seen)-1].msgs
	if len(news) != 1 || news[0].Subject != "arrived" {
		t.Fatalf("new mail announced %+v, want what arrived alone and not what was moved", news)
	}
	locs, err := f.store.Locate(ctx, []store.MessageID{moved[0].ID, moved[1].ID})
	if err != nil {
		t.Fatal(err)
	}
	back, err := f.engine.Move(ctx, locs, ToFolder(moved[0].From))
	if err != nil || len(back) != 2 {
		t.Fatalf("moving back %+v %v", back, err)
	}
	if got := f.subjects(t, account.Inbox); !slices.Equal(got, []string{"m1", "m2", "m3"}) {
		t.Fatalf("the stored inbox after the undo holds %q", got)
	}
	if got := len(uidFlags(t, admin, account.Inbox)); got != 3 {
		t.Fatalf("the server's inbox holds %d after the undo", got)
	}
	if _, err := f.engine.Move(ctx, byUID(t, f, account.Inbox)[:1], ToFolder("Nope")); !errors.Is(err, ErrNoFolder) {
		t.Fatalf("a move to a folder the account lacks: %v", err)
	}
	if _, err := f.engine.Move(ctx, byUID(t, f, account.Inbox)[:1], ToRole(mailapi.RoleJunk)); !errors.Is(err, ErrNoRole) {
		t.Fatalf("a move to a role the account lacks: %v", err)
	}
	if got := len(uidFlags(t, admin, account.Inbox)); got != 3 {
		t.Fatalf("a refused move moved: the inbox holds %d", got)
	}
}

func TestFlaggingReachesTheServerAndTheStore(t *testing.T) {
	srv := imaptest.Start(t)
	admin := srv.Admin()
	imaptest.Append(t, admin, account.Inbox, imaptest.RFC822("one", "1@x", "", "a"))
	f := newFixture(t, srv, testAccount(), password(mailtest.Password), fastBackoff)
	f.start(t)
	f.events.online(t)
	ctx := context.Background()
	locs := byUID(t, f, account.Inbox)
	if err := f.engine.SetFlagged(ctx, locs, true); err != nil {
		t.Fatal(err)
	}
	if got := byUID(t, f, account.Inbox)[0].Flags; got&store.FlagFlagged == 0 {
		t.Fatalf("stored flags %b", got)
	}
	serverHas(t, admin, account.Inbox, 1, imap.FlagFlagged, true)
	if err := f.engine.SetFlagged(ctx, byUID(t, f, account.Inbox), false); err != nil {
		t.Fatal(err)
	}
	if got := byUID(t, f, account.Inbox)[0].Flags; got&store.FlagFlagged != 0 {
		t.Fatalf("stored flags after unflagging %b", got)
	}
	serverHas(t, admin, account.Inbox, 1, imap.FlagFlagged, false)
}
