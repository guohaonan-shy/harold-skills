package app

import (
	"bytes"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/bypass"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/version"
)

// A row of the hand-written command table that names a dyna command which is not there (renamed, removed, or a
// typo) sends a session that follows the advice nowhere.
func TestEveryRowOfTheHandWrittenCommandTablePointsAtARealDynaCommand(t *testing.T) {
	have := map[string]bool{}
	for _, c := range registry.Export(NewRoot(IO{Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}}), version.Version).Commands {
		have[c.Command] = true
	}
	for _, row := range bypass.Table {
		for _, name := range row.Dyna {
			if !have[name] {
				t.Errorf("row %q points at `dyna %s`, which is not a command", row.Key, name)
			}
		}
	}
}
