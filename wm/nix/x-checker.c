#include <stdarg.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

#include <xcb/xcb.h>

#define SIZE 64
#define RED 0x00ff0000u
#define BLUE 0x000000ffu

static void die(const char *format, ...) {
	va_list args;
	va_start(args, format);
	fputs("x-checker: ", stderr);
	vfprintf(stderr, format, args);
	fputc('\n', stderr);
	va_end(args);
	exit(1);
}

static xcb_atom_t intern(xcb_connection_t *x, const char *name) {
	xcb_intern_atom_reply_t *r = xcb_intern_atom_reply(x, xcb_intern_atom(x, 0, (uint16_t)strlen(name), name), NULL);
	if (r == NULL) {
		die("intern %s", name);
	}
	xcb_atom_t atom = r->atom;
	free(r);
	return atom;
}

static void put(xcb_connection_t *x, xcb_window_t win, xcb_atom_t property, xcb_atom_t type, uint8_t format, uint32_t length, const void *data) {
	xcb_generic_error_t *err = xcb_request_check(x, xcb_change_property_checked(x, XCB_PROP_MODE_REPLACE, win, property, type, format, length, data));
	if (err != NULL) {
		die("set property %u on window %#x: X error %u", property, win, err->error_code);
	}
}

static void checker(const xcb_setup_t *setup, uint8_t depth, uint8_t *pixels) {
	const xcb_format_t *f = xcb_setup_pixmap_formats(setup);
	int n = xcb_setup_pixmap_formats_length(setup);
	int i = 0;
	while (i < n && f[i].depth != depth) {
		i++;
	}
	if (i == n || f[i].bits_per_pixel != 32) {
		die("depth %u has no 32-bit pixmap format", depth);
	}
	for (int y = 0; y < SIZE; y++) {
		for (int px = 0; px < SIZE; px++) {
			uint32_t v = (px + y) % 2 == 0 ? RED : BLUE;
			uint8_t *p = pixels + 4 * (y * SIZE + px);
			if (setup->image_byte_order == XCB_IMAGE_ORDER_LSB_FIRST) {
				p[0] = (uint8_t)v, p[1] = (uint8_t)(v >> 8), p[2] = (uint8_t)(v >> 16), p[3] = 0;
			} else {
				p[0] = 0, p[1] = (uint8_t)(v >> 16), p[2] = (uint8_t)(v >> 8), p[3] = (uint8_t)v;
			}
		}
	}
}

int main(int argc, char **argv) {
	if (argc != 3) {
		die("usage: x-checker <class> <drawn-property>");
	}
	const char *class = argv[1];
	xcb_connection_t *x = xcb_connect(NULL, NULL);
	if (xcb_connection_has_error(x)) {
		die("connect to $DISPLAY: error %d", xcb_connection_has_error(x));
	}
	const xcb_setup_t *setup = xcb_get_setup(x);
	xcb_screen_t *screen = xcb_setup_roots_iterator(setup).data;
	static uint8_t pixels[4 * SIZE * SIZE];
	checker(setup, screen->root_depth, pixels);

	xcb_window_t win = xcb_generate_id(x);
	xcb_gcontext_t gc = xcb_generate_id(x);
	uint32_t values[] = {screen->black_pixel, XCB_EVENT_MASK_EXPOSURE | XCB_EVENT_MASK_STRUCTURE_NOTIFY};
	xcb_generic_error_t *err = xcb_request_check(x, xcb_create_window_checked(x, screen->root_depth, win, screen->root, 0, 0, SIZE, SIZE, 0,
		XCB_WINDOW_CLASS_INPUT_OUTPUT, screen->root_visual, XCB_CW_BACK_PIXEL | XCB_CW_EVENT_MASK, values));
	if (err != NULL) {
		die("create the window: X error %u", err->error_code);
	}
	if ((err = xcb_request_check(x, xcb_create_gc_checked(x, gc, win, 0, NULL))) != NULL) {
		die("create the graphics context: X error %u", err->error_code);
	}
	size_t len = strlen(class);
	char wm_class[2 * 256];
	if (len >= 256) {
		die("class %s is longer than 255 bytes", class);
	}
	memcpy(wm_class, class, len + 1);
	memcpy(wm_class + len + 1, class, len + 1);
	put(x, win, XCB_ATOM_WM_CLASS, XCB_ATOM_STRING, 8, (uint32_t)(2 * (len + 1)), wm_class);
	put(x, win, intern(x, "_NET_WM_NAME"), intern(x, "UTF8_STRING"), 8, (uint32_t)strlen("x-checker"), "x-checker");
	uint32_t pid = (uint32_t)getpid();
	put(x, win, intern(x, "_NET_WM_PID"), XCB_ATOM_CARDINAL, 32, 1, &pid);
	if ((err = xcb_request_check(x, xcb_map_window_checked(x, win))) != NULL) {
		die("map the window: X error %u", err->error_code);
	}

	xcb_atom_t drawn = intern(x, argv[2]);
	int width = SIZE, height = SIZE;
	xcb_generic_event_t *ev;
	while ((ev = xcb_wait_for_event(x)) != NULL) {
		switch (ev->response_type & ~0x80) {
		case XCB_CONFIGURE_NOTIFY: {
			xcb_configure_notify_event_t *c = (xcb_configure_notify_event_t *)ev;
			if (c->window == win) {
				width = c->width;
				height = c->height;
			}
			break;
		}
		case XCB_EXPOSE:
			if (((xcb_expose_event_t *)ev)->count == 0) {
				xcb_clear_area(x, 0, win, 0, 0, 0, 0);
				xcb_put_image(x, XCB_IMAGE_FORMAT_Z_PIXMAP, win, gc, SIZE, SIZE, (int16_t)((width - SIZE) / 2), (int16_t)((height - SIZE) / 2), 0,
					screen->root_depth, sizeof(pixels), pixels);
				char size[32];
				int n = snprintf(size, sizeof(size), "%dx%d", width, height);
				put(x, win, drawn, XCB_ATOM_STRING, 8, (uint32_t)n, size);
			}
			break;
		case 0:
			die("X error %u", ((xcb_generic_error_t *)ev)->error_code);
		}
		free(ev);
	}
	die("the X connection closed: error %d", xcb_connection_has_error(x));
}
