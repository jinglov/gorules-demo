package funcs

import (
	"strings"

	enginefuncs "github.com/jinglov/gorules-engine/rengine/funcs"
)

// IsHighRisk is an example of a business-specific rule function.
type IsHighRisk struct{}

var _ enginefuncs.IFun = IsHighRisk{}
var _ enginefuncs.IDFun = IsHighRisk{}
var _ enginefuncs.IArgc = IsHighRisk{}

func (IsHighRisk) Label() string { return "ishighrisk" }
func (IsHighRisk) Argc() int     { return 1 }
func (IsHighRisk) Exec(args ...string) string {
	if len(args) == 1 && strings.EqualFold(args[0], "high") {
		return enginefuncs.True
	}
	return enginefuncs.False
}
