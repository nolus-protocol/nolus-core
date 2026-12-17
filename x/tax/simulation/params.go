package simulation

import (
	"fmt"
	"math/rand"

	types "github.com/Nolus-Protocol/nolus-core/x/tax/typesv2"
	"github.com/cosmos/cosmos-sdk/x/simulation"

	simtypes "github.com/cosmos/cosmos-sdk/types/simulation"
)

// ParamChanges defines the parameters that can be modified by param change proposals
// on the simulation.
func ParamChanges(r *rand.Rand) []simtypes.LegacyParamChange {
	return []simtypes.LegacyParamChange{
		simulation.NewSimLegacyParamChange(types.ModuleName, keyFeeRate,
			func(r *rand.Rand) string {
				return fmt.Sprint(GenRandomFeeRate(r))
			},
		),
	}
}
