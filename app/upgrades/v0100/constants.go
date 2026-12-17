package v0100

import (
	store "github.com/cosmos/cosmos-sdk/store/v2/types"

	"github.com/Nolus-Protocol/nolus-core/app/upgrades"
)

const UpgradeName = "v0.10.0"

var Upgrade = upgrades.Upgrade{
	UpgradeName:          UpgradeName,
	CreateUpgradeHandler: CreateUpgradeHandler,
	// x/params is deliberately not in Deleted: the store loader skips unmounted keys, so its data stays orphaned.
	StoreUpgrades: store.StoreUpgrades{
		Added:   []string{},
		Deleted: []string{},
	},
}
