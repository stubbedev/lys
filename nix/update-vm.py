HOME = f"/home/{USER}"
MAIL = f"{HOME}/.local/share/lys-mail"
FORMER_ACCOUNTS = f"{HOME}/.config/lys-mail/accounts.yaml"
REMINDERS = f"{HOME}/.local/share/lys-shell/reminders.json"


def user(command):
    return machine.succeed(as_alice(command))


def stored():
    counts = ", ".join(f"(SELECT count(*) FROM {what})" for what in ("accounts", "messages", "messages WHERE pending != 0"))
    return user(f'sqlite3 -readonly {MAIL}/mail.db "SELECT {counts}"').strip()


def mail_program():
    pid = user("systemctl --user show --property MainPID --value lys-mail.service").strip()
    return pid, machine.succeed(f"readlink /proc/{pid}/exe").strip()


def each_once(command, *titles):
    listed = user(f"lysctl {command}")
    counts = {title: listed.count(title) for title in titles}
    assert set(counts.values()) == {1}, f"lysctl {command} lists {counts}:\n{listed}"


def new_login():
    machine.succeed("systemctl stop greetd.service", f"systemctl stop user@$(id -u {USER}).service")
    machine.wait_until_fails(f"test -e {RUNTIME}", timeout=60)
    machine.succeed("rm -f /run/greetd.run", "systemctl start greetd.service")
    machine.wait_until_succeeds(as_alice("systemctl --user is-active lys-mail.service"), timeout=120)


KEPT = "2|10|6"

with subtest("the Mail of before serves its mail"):
    machine.succeed(
        as_alice("systemctl --user stop lys-mail.service"),
        f"install -d -m 700 -o {USER} -g users {MAIL}",
        f"rm -f {MAIL}/mail.db {MAIL}/mail.db-wal {MAIL}/mail.db-shm",
        f"gunzip -c {params['mail']} > {MAIL}/mail.db",
        f"chown {USER}:users {MAIL}/mail.db",
        as_alice("systemctl --user start lys-mail.service"),
    )
    former = mail_program()
    assert params["version"] in former[1], f"lys-mail runs {former}"
    assert stored() == KEPT, f"it holds {stored()}"

with subtest("an update while the session runs"):
    machine.succeed(f"{BASE}/specialisation/update-from-{params['version']}-next/bin/switch-to-configuration test")
    assert mail_program() == former, f"the switch left {mail_program()} running, not {former}"
    each_once("account list", "ada@example.org", "ada@private.example")
    machine.wait_until_succeeds("journalctl -b --no-pager _SYSTEMD_USER_UNIT=lys-mail.service | grep -F 'changed; serving 2 accounts'", timeout=30)
    assert stored() == KEPT, f"the Mail of before holds {stored()}"
    machine.succeed(f"[ {FORMER_ACCOUNTS} -ef {HOME}/.config/lys/accounts.yaml ]")
    each_once("todo list", "call the bank", "water the plants")
    machine.fail(f"test -e {REMINDERS}")

for login in ("the next login", "the one after"):
    with subtest(login):
        new_login()
        assert params["version"] not in mail_program()[1], f"lys-mail runs {mail_program()}"
        each_once("mail accounts", "ada@example.org", "ada@private.example")
        assert stored() == KEPT, f"Mail holds {stored()}"
        each_once("calendar list --json", f"{HOME}/calendars/work", f"{HOME}/calendars/home")
        machine.wait_until_succeeds(f"{as_alice('lysctl calendar events --from 2099-03-01 --until 2099-03-05')} | grep Dentist", timeout=30)
        each_once("calendar events --from 2099-03-01 --until 2099-03-05", "Planning", "Dentist")
        each_once("todo list", "call the bank", "water the plants")
        each_once("contact list", "Nora Lind", "Jonas Weber")
        each_once("note list", "Leek soup")
        failed_units = user("systemctl --user list-units --state=failed --no-legend --plain").strip()
        assert not failed_units, f"units failed: {failed_units}"
