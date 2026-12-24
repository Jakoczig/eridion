package lannet

import (
	"errors"
	"fmt"
	"strings"
	"syscall"
)

// Windows Sockets error numbers (net.Listen on Windows returns these as
// syscall.Errno; Go's syscall.EADDRINUSE there is a different, invented
// value).
const (
	wsaEACCES        = 10013
	wsaEADDRINUSE    = 10048
	wsaEADDRNOTAVAIL = 10049
)

// BindAdvice turns a failed listen on address:port into a message the
// player can act on.
func BindAdvice(err error, address string, port int) string {
	var errno syscall.Errno
	isErrno := errors.As(err, &errno)
	text := strings.ToLower(err.Error())
	switch {
	case isErrno && (errno == syscall.EADDRINUSE || errno == wsaEADDRINUSE),
		strings.Contains(text, "address already in use"), strings.Contains(text, "only one usage of each socket address"):
		return fmt.Sprintf("Port %d is already in use on %s. Choose another port, or close the program that uses it (perhaps another ERIDION).", port, address)
	case isErrno && (errno == syscall.EADDRNOTAVAIL || errno == wsaEADDRNOTAVAIL),
		strings.Contains(text, "cannot assign requested address"), strings.Contains(text, "requested address is not valid"):
		return fmt.Sprintf("%s is no longer assigned to this PC. Refresh the network adapters and choose again.", address)
	case isErrno && (errno == syscall.EACCES || errno == wsaEACCES),
		strings.Contains(text, "permission denied"), strings.Contains(text, "forbidden by its access permissions"):
		return fmt.Sprintf("Windows refused port %d on %s. Hyper-V, WSL or Docker may have reserved it (see \"netsh interface ipv4 show excludedportrange protocol=tcp\"), or security software blocks it. Choose another port.", port, address)
	}
	return fmt.Sprintf("Cannot listen on %s port %d: %v", address, port, err)
}
