package v080

import (
	store "github.com/cosmos/cosmos-sdk/store/v2/types"

	"github.com/Nolus-Protocol/nolus-core/app/upgrades"
)

const (
	// UpgradeName defines the on-chain upgrades name.
	UpgradeName = "v0.8.0"

	// The x/crisis and capability modules are gone from the dependency tree; their store keys are kept as literals.
	crisisStoreKey     = "crisis"
	capabilityStoreKey = "capability"
)

var Upgrade = upgrades.Upgrade{
	UpgradeName:          UpgradeName,
	CreateUpgradeHandler: CreateUpgradeHandler,
	StoreUpgrades: store.StoreUpgrades{
		Added:   []string{},
		Deleted: []string{crisisStoreKey, capabilityStoreKey},
	},
}
