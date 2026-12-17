package simulation

import (
	"encoding/json"
	"fmt"
	"math/rand"

	types "github.com/Nolus-Protocol/nolus-core/x/tax/typesv2"
	"github.com/cosmos/cosmos-sdk/types/module"
)

// keyFeeRate names the simulated parameter; it was the x/params key of the field.
const keyFeeRate = "FeeRate"

// GenRandomFeeRate generates random FeeRate in range [0-100].
func GenRandomFeeRate(r *rand.Rand) int32 {
	return int32(r.Intn(101))
}

// RandomizedGenState generates a random GenesisState for tax.
func RandomizedGenState(simState *module.SimulationState) {
	var feeRate int32

	simState.AppParams.GetOrGenerate(
		keyFeeRate, &feeRate, simState.Rand,
		func(r *rand.Rand) { feeRate = GenRandomFeeRate(r) },
	)
	params := types.NewParams(feeRate, types.DefaultTreasuryAddress, types.DefaultBaseDenom)

	taxGenesis := types.NewGenesisState(params)

	bz, err := json.MarshalIndent(&taxGenesis, "", " ")
	if err != nil {
		panic(err)
	}
	fmt.Printf("Selected randomly generated tax parameters:\n%s\n", bz)
	simState.GenState[types.ModuleName] = simState.Cdc.MustMarshalJSON(taxGenesis)
}
