// SPDX-License-Identifier: MIT (see LICENSE)

package testkit

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// The stand's numbers are driver.asm's.
func TestConstants(t *testing.T) {
	source, err := os.ReadFile("../driver.asm")
	require.NoError(t, err)
	equ := map[string]int{}
	for _, m := range regexp.MustCompile(`(?m)^(\w+)\s+equ (#?)(\w+)`).FindAllStringSubmatch(string(source), -1) {
		base := 10
		if m[2] != "" {
			base = 16
		}
		value, err := strconv.ParseInt(m[3], base, 32)
		require.NoError(t, err, m[0])
		equ[m[1]] = int(value)
	}
	require.Equal(t, map[string]int{"FileAt": FileAt, "FileLength": FileLength, "FileResident": FileResident,
		"FileWords": FileWords, "FileHeader": FileHeader, "FileLeast": FileLeast, "FileMost": FileMost, "Storage": StorageKind, "Machine": MachineKind, "Once": OnceKind, "Tagged": TaggedKind, "MachineRoom": MachineRoom, "TurboExact": TurboExact, "MaySwitch": MaySwitch, "StackRoom": StackRoom, "Init": Init, "Shutdown": Shutdown,
		"NoRow": NoRow, "OffNumber": OffNumber,
		"Start": Start, "Use": Use, "Read": Read, "Write": Write, "End": Entries, "ErrMedia": ErrMedia,
		"ErrNoDisk": ErrNoDisk, "ErrCard": ErrCard, "ErrProtected": ErrProtected, "BlockSize": BlockSize,
		"RowName": RowName, "RowNameLength": RowNameLength, "RowLength": RowLength}, equ)
}

// The built files have the header the installer needs, and MENU.INI a rule for the kit's driver.
func TestHeaders(t *testing.T) {
	for _, name := range []string{"NEMO", "SMUC", "HELLO"} {
		CheckHeader(t, File(t, name))
	}
	for _, name := range []string{"HELLOM", "SCO", "GMX", "ATM", "ETS"} {
		checkHeader(t, File(t, name), MachineKind)
	}
	checkHeader(t, File(t, "RAMD"), OnceKind)
	checkHeader(t, File(t, "GS"), TaggedKind)
	rules := File(t, "MENU.INI")
	require.LessOrEqual(t, len(rules), 255)
	lines := strings.Split(string(rules), "\n")
	for _, prefix := range []string{"NEMO:ebc,ets,pen,zx|S;", "SMUC:sco,gmx,-esx|S;", "SCO:sco;", "GMX:gmx;",
		"ATM:atm,ebc;", "ETS:ets;", "GS;", "RAMD:ets,-esx;"} {
		found := false
		for _, line := range lines {
			found = found || strings.HasPrefix(line, prefix)
		}
		require.True(t, found, prefix)
	}
}
