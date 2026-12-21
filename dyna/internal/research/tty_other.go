//go:build !darwin && !linux

package research

import (
	"io"
	"os"
)

func readSecretTTY(*os.File, io.Writer) (string, bool, error) {
	return "", false, nil
}
