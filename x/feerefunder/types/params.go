package types

import (
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"gopkg.in/yaml.v2"

	"github.com/Nolus-Protocol/nolus-core/app/params"
)

var DefaultFees = Fee{
	RecvFee:    nil,
	AckFee:     sdk.NewCoins(sdk.NewCoin(params.DefaultBondDenom, math.NewInt(1000))),
	TimeoutFee: sdk.NewCoins(sdk.NewCoin(params.DefaultBondDenom, math.NewInt(1000))),
}

// NewParams creates a new Params instance.
func NewParams(minfee Fee) Params {
	return Params{MinFee: minfee}
}

// DefaultParams returns a default set of parameters.
func DefaultParams() Params {
	return NewParams(DefaultFees)
}

// Validate validates the set of params.
func (p Params) Validate() error {
	return p.MinFee.Validate()
}

// String implements the Stringer interface.
func (p Params) String() string {
	out, _ := yaml.Marshal(p)
	return string(out)
}
