RED, BLUE = b"\xff\x00\x00", b"\x00\x00\xff"
SIZE = 64


def output_pixels(name):
    return scanout(name, params["heads"][name])


def checker_pixels(pixels):
    return [i for i in range(len(pixels) // 3) if pixels[3 * i : 3 * i + 3] in (RED, BLUE)]


def checkerboard_on(name, want):
    width, height, pixels = output_pixels(name)
    hits = [(i % width, i // width) for i in checker_pixels(pixels)]
    assert hits, f"{name} shows no checkerboard pixel"
    left, top = min(x for x, _ in hits), min(y for _, y in hits)
    right, bottom = max(x for x, _ in hits) + 1, max(y for _, y in hits) + 1
    assert (right - left, bottom - top) == (SIZE, SIZE), f"{name}: the {SIZE}x{SIZE} checkerboard covers {right - left}x{bottom - top} pixels"
    assert (left, top) == want, f"{name}: the checkerboard is at {left},{top}, want {want}, the centre of its X window"
    for y in range(top, bottom):
        for x in range(left, right):
            want_pixel = RED if (x - left + y - top) % 2 == 0 else BLUE
            got = pixels[3 * (y * width + x) : 3 * (y * width + x) + 3]
            assert got == want_pixel, f"{name}: pixel {x},{y} is {got.hex()}, want {want_pixel.hex()}: the X buffer was resampled"
    return left, top


def flips(output):
    return next(o["flips"] for o in json.loads(machine.succeed(as_alice("lysctl output frames --json"))) if o["output"] == output)


def drawn_size(x_window):
    prop = params["drawnProperty"]
    found = re.fullmatch(rf'{re.escape(prop)} = "(\d+)x(\d+)"', machine.succeed(in_x(f"{params['xprop']} -id {x_window['id']} -notype {prop}")).strip())
    return (int(found[1]), int(found[2])) if found else None


def settled(output, window_id):
    seen = []

    def still():
        window = next(w for w in windows() if w["id"] == window_id)
        x_window = next((w for w in x_windows() if w["class"] == window["app_id"]), None)
        if x_window is None:
            return None
        size = drawn_size(x_window)
        seen.append((window["rect"], x_geometry(x_window), size, flips(output)))
        placed = x_geometry(x_window) == to_x(window["rect"])
        drawn = size == (x_window["width"], x_window["height"])
        return (window, x_window) if placed and drawn and len(seen) > 1 and seen[-1] == seen[-2] else None

    return wait_for(f"the checker on {output} placed and drawn at its size, with no frame flipped for a second", still)


def centre(output, x_window, largest):
    ox, oy = x_origin(output, largest)
    return x_window["x"] - ox + (x_window["width"] - SIZE) // 2, x_window["y"] - oy + (x_window["height"] - SIZE) // 2


def open_checker(output):
    before = {w["id"] for w in windows()}
    launch(output)
    window = wait_for(f"a checker on {output}", lambda: next((w for w in windows() if w["id"] not in before), None))
    assert window["output"] == output, f"the checker opened on {window['output']}, want {output}"
    window, x_window = settled(output, window["id"])
    assert_unscaled(window, x_window)
    return window, x_window


try:
    outs = {o["name"]: o for o in outputs()}
    largest = max(o["scale"] for o in outs.values())
    assert_physical_root()
    for o in outs.values():
        x, _ = x_origin(o, largest)
        print(f"{o['name']}: scale {o['scale']}, logical {o['rect']}, X origin {x}")

    hidpi, hidpi_x = open_checker("Virtual-1")
    machine.succeed(as_alice("lysctl window focus right"))
    plain, plain_x = open_checker("Virtual-2")
    assert plain_x["x"] == outs["Virtual-1"]["mode"]["width"] + plain["rect"]["x"] - outs["Virtual-2"]["rect"]["x"], f"the plain output's window is at X {plain_x['x']}"
    print(f"HiDPI checker: logical {hidpi['rect']}, X {x_geometry(hidpi_x)}")
    print(f"plain checker: logical {plain['rect']}, X {x_geometry(plain_x)}")

    for name, window in (("Virtual-1", hidpi), ("Virtual-2", plain)):
        _, x_window = settled(name, window["id"])
        print(f"{name}: the checkerboard lands pixel for pixel at {checkerboard_on(name, centre(outs[name], x_window, largest))}")

    start = (hidpi["rect"]["x"] + hidpi["rect"]["width"] // 3, hidpi["rect"]["y"] + hidpi["rect"]["height"] // 3)
    for name, window in (("Virtual-1", hidpi), ("Virtual-2", plain)):
        r, o = window["rect"], outs[name]
        lx, ly = r["x"] + r["width"] // 3, r["y"] + r["height"] // 3
        pointer_to(device(start[0], largest), device(start[1], largest))
        pointer_by(lx - start[0], ly - start[1])
        ox, oy = x_origin(o, largest)
        want = (ox + device(lx - o["rect"]["x"], o["scale"]), oy + device(ly - o["rect"]["y"], o["scale"]))
        seen = []

        def arrived():
            seen.append(x_pointer())
            p = seen[-1]
            return p if abs(p[0] - want[0]) <= 1 and abs(p[1] - want[1]) <= 1 else None

        try:
            got = wait_for(f"the X pointer over the {name} checker", arrived, 30)
        except AssertionError:
            raise AssertionError(f"the pointer at logical {lx},{ly} put the X pointer at {seen[-1]}, want {want}") from None
        print(f"{name}: the pointer at logical {lx},{ly} is at {got} in X, want {want}")
except Exception:
    report_failure()
    dump(["/tmp/checker-hidpi.log", "/tmp/checker-plain.log"])
    raise
