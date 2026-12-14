// Package calllog holds what the writer of ~/.idea-loop/log/dyna-calls-<YYYY-MM>.jsonl (app) and the places that
// start dyna for tests share: the switch that keeps a run out of that log.
package calllog

// EnvOff turns the call log off for the process and everything it starts: `dyna test exec` and the Go tests that
// start a built dyna set it, so test runs do not count as calls of the session that ran them.
const EnvOff = "DYNA_NO_CALL_LOG"

// Off reports whether v, the value of EnvOff, turns the call log off: anything but empty and "0".
func Off(v string) bool { return v != "" && v != "0" }
