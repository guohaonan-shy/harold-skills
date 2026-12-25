package runtime

import (
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/hookio"
)

func TestWithHookRuntimeEnvAntigravityPassthrough(t *testing.T) {
	const wantDir = "/custom/agy"
	values := map[string]string{
		envAntigravityAppDataDir: wantDir,
		"ORCA_APP_VERSION":       "1.4.314",
	}
	baseEnv := func(k string) string { return values[k] }
	baseLookup := func(k string) (string, bool) { v, ok := values[k]; return v, ok }

	gotEnv, gotLookup := withHookRuntimeEnv(baseEnv, baseLookup, hookio.Event{
		Protocol: hookio.ProtocolCamel,
	})

	if got := gotEnv(envAntigravityAppDataDir); got != wantDir {
		t.Fatalf("Env(%s) = %q, want %q", envAntigravityAppDataDir, got, wantDir)
	}
	gotVal, ok := gotLookup(envAntigravityAppDataDir)
	if !ok || gotVal != wantDir {
		t.Fatalf("LookupEnv(%s) = (%q, %v), want (%q, true)", envAntigravityAppDataDir, gotVal, ok, wantDir)
	}
}
