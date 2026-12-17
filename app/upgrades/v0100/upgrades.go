package v0100

import (
	"context"
	"fmt"

	"github.com/cosmos/cosmos-sdk/codec"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/module"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
	upgradetypes "github.com/cosmos/cosmos-sdk/x/upgrade/types"

	"github.com/Nolus-Protocol/nolus-core/app/keepers"
)

// CreateUpgradeHandler for v0.10.0 runs the module migrations of the SDK v0.55 move. It fails with
// ErrKeyRotationFeePoolOccupied when an ordinary account holds the staking key rotation fee pool address.
func CreateUpgradeHandler(
	mm *module.Manager,
	configurator module.Configurator,
	ak *keepers.AppKeepers,
	_ codec.Codec,
) upgradetypes.UpgradeHandler {
	return func(c context.Context, _ upgradetypes.Plan, vm module.VersionMap) (module.VersionMap, error) {
		ctx := sdk.UnwrapSDKContext(c)

		poolAddr := authtypes.NewModuleAddress(stakingtypes.KeyRotationFeePoolName)
		if acc := ak.AccountKeeper.GetAccount(ctx, poolAddr); acc != nil {
			if _, isModule := acc.(sdk.ModuleAccountI); !isModule {
				return vm, fmt.Errorf("%s: %w: %s", UpgradeName, ErrKeyRotationFeePoolOccupied, poolAddr)
			}
		}

		ctx.Logger().Info("Starting module migrations...")
		vm, err := mm.RunMigrations(ctx, configurator, vm)
		if err != nil {
			return vm, fmt.Errorf("%s: run module migrations: %w", UpgradeName, err)
		}

		ctx.Logger().Info(fmt.Sprintf("Migration {%s} applied", UpgradeName))
		return vm, nil
	}
}
