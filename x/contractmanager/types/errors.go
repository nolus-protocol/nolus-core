package types

import (
	"cosmossdk.io/errors"
)

// x/contractmanager module sentinel errors.
var (
	ErrSudoOutOfGas = errors.Register(ModuleName, 1103, "sudo handling went beyond the gas limit allowed by the module")
)
