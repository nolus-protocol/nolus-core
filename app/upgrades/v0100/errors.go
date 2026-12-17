package v0100

import "errors"

var ErrKeyRotationFeePoolOccupied = errors.New("an ordinary account holds the key rotation fee pool address")
