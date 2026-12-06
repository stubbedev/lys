with logs_on_failure(machine, greeter_logs):
    await_gate(machine)
    splash, _ = hand_over(machine)
    starts_beside_boot_jobs(machine)
    splash_quit_once(machine, "the greeter's first frame is on screen")
    log_in(machine, splash.size)
    login_breakdown(machine)
    survives_switch(machine)
