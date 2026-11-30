#define _GNU_SOURCE
#include <errno.h>
#include <fcntl.h>
#include <signal.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/prctl.h>
#include <sys/socket.h>
#include <sys/wait.h>
#include <unistd.h>

enum { max_fds_a_msg = 200, max_fds = 4096 };

struct message {
	uint32_t size;
	uint32_t count;
	int fds[max_fds];
	char *body;
};

static void die(const char *what) {
	fprintf(stderr, "handover-interpose: %s: %s\n", what, strerror(errno));
	exit(2);
}

static void fail(const char *what) {
	fprintf(stderr, "handover-interpose: %s\n", what);
	exit(2);
}

static void read_full(int fd, void *p, size_t n) {
	char *at = p;
	while (n > 0) {
		ssize_t got = read(fd, at, n);
		if (got < 0 && errno == EINTR)
			continue;
		if (got < 0)
			die("read");
		if (got == 0)
			fail("the other side closed the handover");
		at += got;
		n -= (size_t)got;
	}
}

static void write_full(int fd, const void *p, size_t n) {
	const char *at = p;
	while (n > 0) {
		ssize_t put = write(fd, at, n);
		if (put < 0 && errno == EINTR)
			continue;
		if (put < 0)
			die("write");
		at += put;
		n -= (size_t)put;
	}
}

static void receive(int fd, struct message *m) {
	unsigned char head[8];
	read_full(fd, head, sizeof head);
	m->size = (uint32_t)head[0] | (uint32_t)head[1] << 8 | (uint32_t)head[2] << 16 | (uint32_t)head[3] << 24;
	m->count = (uint32_t)head[4] | (uint32_t)head[5] << 8 | (uint32_t)head[6] << 16 | (uint32_t)head[7] << 24;
	if (m->count > max_fds)
		fail("too many fds");
	uint32_t have = 0;
	while (have < m->count) {
		char one;
		struct iovec iov = {.iov_base = &one, .iov_len = 1};
		char control[CMSG_SPACE(max_fds_a_msg * sizeof(int))];
		struct msghdr msg = {.msg_iov = &iov, .msg_iovlen = 1, .msg_control = control, .msg_controllen = sizeof control};
		ssize_t got = recvmsg(fd, &msg, MSG_CMSG_CLOEXEC);
		if (got < 0 && errno == EINTR)
			continue;
		if (got < 0)
			die("recvmsg");
		if (got == 0)
			fail("the other side closed the handover");
		for (struct cmsghdr *c = CMSG_FIRSTHDR(&msg); c != NULL; c = CMSG_NXTHDR(&msg, c)) {
			if (c->cmsg_level != SOL_SOCKET || c->cmsg_type != SCM_RIGHTS)
				continue;
			size_t n = (c->cmsg_len - CMSG_LEN(0)) / sizeof(int);
			if (have + n > m->count)
				fail("more fds than announced");
			memcpy(&m->fds[have], CMSG_DATA(c), n * sizeof(int));
			have += (uint32_t)n;
		}
	}
	m->body = malloc(m->size + 1);
	if (m->body == NULL)
		die("malloc");
	read_full(fd, m->body, m->size);
	m->body[m->size] = 0;
}

static void send_message(int fd, const struct message *m) {
	unsigned char head[8];
	for (int i = 0; i < 4; i++) {
		head[i] = (unsigned char)(m->size >> (8 * i));
		head[4 + i] = (unsigned char)(m->count >> (8 * i));
	}
	write_full(fd, head, sizeof head);
	for (uint32_t sent = 0; sent < m->count;) {
		uint32_t n = m->count - sent;
		if (n > max_fds_a_msg)
			n = max_fds_a_msg;
		char one = 1;
		struct iovec iov = {.iov_base = &one, .iov_len = 1};
		char control[CMSG_SPACE(max_fds_a_msg * sizeof(int))];
		memset(control, 0, sizeof control);
		struct msghdr msg = {.msg_iov = &iov, .msg_iovlen = 1, .msg_control = control, .msg_controllen = CMSG_SPACE(n * sizeof(int))};
		struct cmsghdr *c = CMSG_FIRSTHDR(&msg);
		c->cmsg_level = SOL_SOCKET;
		c->cmsg_type = SCM_RIGHTS;
		c->cmsg_len = CMSG_LEN(n * sizeof(int));
		memcpy(CMSG_DATA(c), &m->fds[sent], n * sizeof(int));
		if (sendmsg(fd, &msg, 0) < 0) {
			if (errno == EINTR)
				continue;
			die("sendmsg");
		}
		sent += n;
	}
	write_full(fd, m->body, m->size);
}

static void release(struct message *m) {
	for (uint32_t i = 0; i < m->count; i++)
		close(m->fds[i]);
	free(m->body);
}

static void end(pid_t child, const char *stage) {
	if (kill(child, SIGKILL) < 0)
		die("kill the new lys-wm");
	if (waitpid(child, NULL, 0) < 0)
		die("wait for the new lys-wm");
	fprintf(stderr, "handover-interpose: killed the new lys-wm at %s\n", stage);
	exit(1);
}

int main(int argc, char **argv) {
	if (argc < 3)
		fail("usage: handover-interpose state|ready|commit <lys-wm> <args>...");
	const char *stage = argv[1];
	if (strcmp(stage, "state") != 0 && strcmp(stage, "ready") != 0 && strcmp(stage, "commit") != 0)
		fail("the stage is state, ready or commit");
	char **real = &argv[2];
	int handover = -1;
	for (int i = 3; i < argc; i++) {
		if (strcmp(argv[i], "--handover-info") == 0) {
			execv(real[0], real);
			die("exec the new lys-wm");
		}
		if (strcmp(argv[i], "--handover-fd") == 0 && i + 1 < argc)
			handover = atoi(argv[i + 1]);
	}
	if (handover < 0)
		fail("no --handover-fd");
	int old = fcntl(handover, F_DUPFD_CLOEXEC, 0);
	if (old < 0)
		die("keep the handover fd");
	int pair[2];
	if (socketpair(AF_UNIX, SOCK_STREAM | SOCK_CLOEXEC, 0, pair) < 0)
		die("socketpair");
	pid_t child = fork();
	if (child < 0)
		die("fork");
	if (child == 0) {
		if (prctl(PR_SET_PDEATHSIG, SIGKILL) < 0)
			die("prctl");
		if (dup2(pair[1], handover) < 0)
			die("dup2");
		execv(real[0], real);
		die("exec the new lys-wm");
	}
	close(pair[1]);
	close(handover);

	struct message m;
	receive(old, &m);
	send_message(pair[0], &m);
	release(&m);
	if (strcmp(stage, "state") == 0)
		end(child, stage);
	receive(pair[0], &m);
	if (strcmp(stage, "ready") == 0)
		end(child, stage);
	send_message(old, &m);
	release(&m);
	receive(old, &m);
	end(child, stage);
}
