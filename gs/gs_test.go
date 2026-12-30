// SPDX-License-Identifier: MIT (see LICENSE)

package gs

import (
	"testing"

	"qc/drivers/testkit"
)

func TestTagged(t *testing.T) {
	card := []byte{0}
	testkit.CheckTagged(t, testkit.File(t, "GS"),
		testkit.TaggedCase{InstallerCase: testkit.InstallerCase{Name: "absent", Machine: "PEN"}},
		testkit.TaggedCase{InstallerCase: gsProbe("GS", replies{0x23: {8}}), Tag: "GS "},
		testkit.TaggedCase{InstallerCase: gsProbe("NeoGS", replies{0x23: {126}, 0x1D: {0x8B}, 0x11: {0x30}}),
			Tag: "NGS", Key: 'O'},
		testkit.TaggedCase{InstallerCase: gsProbe("GS with 2 MB", replies{0x23: {63}, 0x1D: {0x8B}, 0x11: {0xFF}}), Tag: "GS "},
		testkit.TaggedCase{InstallerCase: gsProbe("PiCard's GS", replies{0x23: {63}, 0x1D: {0}, 0x11: {0}}), Tag: "GS "},
		testkit.TaggedCase{InstallerCase: gsProbe("GS with 2 MB and few commands", replies{0x23: {63}}), Tag: "GS "},
		testkit.TaggedCase{InstallerCase: gsProbe("no pages counted", replies{0x23: {0}})},
		testkit.TaggedCase{InstallerCase: gsProbe("QC's adapter", replies{0x23: {0, 'Q'}, 0x20: card}),
			Tag: "NSD", Storage: true},
		testkit.TaggedCase{InstallerCase: gsProbe("QC's adapter, no card", replies{0x23: {0, 'Q'}, 0x20: {1}}), Tag: "NSD"},
		testkit.TaggedCase{InstallerCase: gsProbe("another adapter, no card", replies{0x20: {1}}), Tag: "NSD"},
		testkit.TaggedCase{InstallerCase: gsProbe("another adapter that stays", replies{0x20: card}),
			Tag: "NGS", Key: 'O'},
	)
}

func gsProbe(name string, board replies) testkit.InstallerCase {
	return testkit.InstallerCase{Name: name, Machine: "PEN", Device: func(testkit.Host) testkit.Device {
		return &mailbox{replies: board}
	}}
}

// The bytes a program on the board answers a command with. It leaves a command it does not know pending.
type replies map[byte][]byte

type mailbox struct {
	replies replies
	pending byte
	answer  []byte
}

func (m *mailbox) In(port uint16) (byte, bool) {
	switch byte(port) {
	case 0xBB:
		if len(m.answer) > 0 {
			return m.pending | 0x80, true
		}
		return m.pending, true
	case 0xB3:
		if len(m.answer) == 0 {
			return 0, true
		}
		value := m.answer[0]
		m.answer = m.answer[1:]
		return value, true
	}
	return 0, false
}

func (m *mailbox) Out(port uint16, value byte) bool {
	if byte(port) != 0xBB {
		return false
	}
	m.pending = 1
	if answer, known := m.replies[value]; known {
		m.pending, m.answer = 0, answer
	}
	return true
}
