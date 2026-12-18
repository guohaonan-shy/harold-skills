//go:build !unix

package session

import "sync"

var blockedFileMu sync.Mutex

func withBlockedFileLock(_ string, fn func() error) error {
	blockedFileMu.Lock()
	defer blockedFileMu.Unlock()
	return fn()
}
