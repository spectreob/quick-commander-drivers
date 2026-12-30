// SPDX-License-Identifier: MIT (see LICENSE)

package ramd

import (
	"testing"

	"qc/drivers/testkit"
)

func TestOnce(t *testing.T) {
	testkit.CheckOnce(t, testkit.File(t, "RAMD"),
		testkit.OnceCase{InstallerCase: testkit.InstallerCase{Name: "other machine", Machine: "PEN"}, Refused: true},
		testkit.OnceCase{InstallerCase: testkit.InstallerCase{Name: "no TR-DOS", Machine: "ETS", NoTrdos: true},
			Refused: true},
		testkit.OnceCase{InstallerCase: testkit.InstallerCase{Name: "no CMOS", Machine: "ETS"}, CMOS: 0x10, Refused: true},
	)
}
