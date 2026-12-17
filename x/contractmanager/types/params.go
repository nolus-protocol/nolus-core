package types

import (
	"gopkg.in/yaml.v2"
)

const DefaultSudoCallGasLimit = uint64(1_000_000)

// NewParams creates a new Params instance.
func NewParams(sudoCallGasLimit uint64) Params {
	return Params{
		SudoCallGasLimit: sudoCallGasLimit,
	}
}

// DefaultParams returns a default set of parameters.
func DefaultParams() Params {
	return NewParams(DefaultSudoCallGasLimit)
}

// Validate validates the set of params.
func (p Params) Validate() error {
	return nil
}

// String implements the Stringer interface.
func (p Params) String() string {
	out, _ := yaml.Marshal(p)
	return string(out)
}
