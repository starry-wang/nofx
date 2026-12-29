// Package paidgate controls commercial market data only, not model inference.
package paidgate

import (
	"errors"
	"os"
)

var ErrDisabled = errors.New("Claw402 paid market data disabled: requires STARRY_PAID_DATA=1")

// Enabled deliberately requires an exact opt-in, independent of wallet presence.
func Enabled() bool { return os.Getenv("STARRY_PAID_DATA") == "1" }
