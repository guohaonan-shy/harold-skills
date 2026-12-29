//go:build !unix

package pr

import "sync"

var stewardFileMu sync.Mutex

func withStewardFileLock(_ string, fn func() error) error {
	stewardFileMu.Lock()
	defer stewardFileMu.Unlock()
	return fn()
}
