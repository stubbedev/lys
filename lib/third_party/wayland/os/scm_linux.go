package os

import (
	"syscall"

	"golang.org/x/sys/unix"
)

// SocketControlMessage is a socket control message
type SocketControlMessage = syscall.SocketControlMessage

// Sockaddr is a socket address
type Sockaddr = unix.Sockaddr

// ParseSocketControlMessage calls a system call to parse a Socket Control Message
func ParseSocketControlMessage(b []byte) ([]SocketControlMessage, error) {
	scms, err := syscall.ParseSocketControlMessage(b)
	return []SocketControlMessage(scms), err
}

// MsgCtrunc is the recvmsg flag reporting that control data was discarded
// for lack of buffer space
const MsgCtrunc = syscall.MSG_CTRUNC

// CmsgSpace returns the buffer size one control message with dataLen bytes
// of data needs
func CmsgSpace(dataLen int) int {
	return syscall.CmsgSpace(dataLen)
}

// ParseUnixRights calls a system call to parse unix rights
func ParseUnixRights(m *SocketControlMessage) (fds []int, err error) {
	return syscall.ParseUnixRights(m)
}

// UnixRights calls a system call
func UnixRights(fd int) []byte {
	return syscall.UnixRights(fd)
}

// Sendmsg sends information on fd using a Sendmsg system call
func Sendmsg(fd int, msg []byte, oob []byte, sockaddr Sockaddr, z int) error {
	return unix.Sendmsg(fd, msg, oob, sockaddr, z)
}

// Close closes the fd
func Close(fd int) error {
	return syscall.Close(fd)
}
