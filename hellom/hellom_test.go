// SPDX-License-Identifier: MIT (see LICENSE)

package hellom

import (
	"testing"

	"qc/drivers/testkit"
)

func TestMachine(t *testing.T) {
	testkit.CheckMachine(t, testkit.File(t, "HELLOM"),
		testkit.MachineCase{Tag: "PEN", Highest: 1, ResidentBytes: 2})
}
