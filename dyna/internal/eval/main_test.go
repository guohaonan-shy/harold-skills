package eval

import (
	"os"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/calllog"
)

// TestMain turns the call log off for every dyna these tests start (execDyna, the runners' IDEA_LOOP_DYNA_BIN): they
// inherit this process's environment, HOME and session id included, and would otherwise file their runs as calls of
// the session that ran `go test`.
func TestMain(m *testing.M) {
	os.Setenv(calllog.EnvOff, "1")
	os.Exit(m.Run())
}
