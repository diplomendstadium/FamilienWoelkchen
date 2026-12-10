package volume

import "testing"

// Nach einer Vergrößerung nullt der Kernel neue Inode-Tabellen im Hintergrund;
// erst wenn alle Gruppen ITABLE_ZEROED tragen, darf nachbelegt werden.
func TestItabellenOffen(t *testing.T) {
	dump := `Filesystem volume name:   fw-nextcloud
Group 0: (Blocks 0-32767) csum 0x57c1 [ITABLE_ZEROED]
  Primary superblock at 0, Group descriptors at 1-4
Group 437: (Blocks 14319616-14352383) csum 0x1a2b [INODE_UNINIT, BLOCK_UNINIT]
Group 438: (Blocks 14352384-14385151) csum 0x1a2c [INODE_UNINIT, BLOCK_UNINIT, ITABLE_ZEROED]
Group 439: (Blocks 14385152-14404095) csum 0xfb41 [INODE_UNINIT]
`
	if g, o := itabellenOffen(dump); g != 4 || o != 2 {
		t.Fatalf("Gruppen %d, offen %d; erwartet 4 und 2", g, o)
	}
	if g, o := itabellenOffen("dumpe2fs 1.47.2\n"); g != 0 || o != 0 {
		t.Fatalf("ohne Gruppen: %d %d", g, o)
	}
}
