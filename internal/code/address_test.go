package code

import (
	"testing"

	"hierax/internal/network"
)

func TestTheAddressIsOnlyOfThisComputerWhenItRunsHere(t *testing.T) {
	r := &Result{Network: []network.Server{{Template: "https://{ip}:18443/", Address: "https://{ip}:18443/"}}}
	if r.onThisComputer(""); r.Network[0].Address != "https://{ip}:18443/" {
		t.Errorf("without a network the address is not made up: %s", r.Network[0].Address)
	}
	if r.onThisComputer("10.0.0.7"); r.Network[0].Address != "https://10.0.0.7:18443/" {
		t.Errorf("address = %s", r.Network[0].Address)
	}
}
