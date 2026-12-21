//go:build darwin

package research

import (
	"fmt"
	"io"
	"os"

	"golang.org/x/sys/unix"
)

func readSecretTTY(f *os.File, promptOut io.Writer) (string, bool, error) {
	fd := int(f.Fd())
	termios, err := unix.IoctlGetTermios(fd, unix.TIOCGETA)
	if err != nil {
		return "", false, nil
	}
	if promptOut != nil {
		fmt.Fprint(promptOut, "Monid API key: ")
	}
	noEcho := *termios
	noEcho.Lflag &^= unix.ECHO
	_ = unix.IoctlSetTermios(fd, unix.TIOCSETA, &noEcho)
	defer func() {
		_ = unix.IoctlSetTermios(fd, unix.TIOCSETA, termios)
		if promptOut != nil {
			fmt.Fprintln(promptOut)
		}
	}()
	secret, readErr := readLineFromFile(f)
	return secret, true, readErr
}
