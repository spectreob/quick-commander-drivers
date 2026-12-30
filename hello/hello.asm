; SPDX-License-Identifier: MIT (see LICENSE)
;
; A minimal resident device for testing the installation contract.
        device noslot64k
        include "../driver.asm"
        org driver.FileAt
file
        db "QCD",0,driver.Storage
        dw fileEnd-file,resident-file
        db relocate_count
        assert $ == driver.FileAt+driver.FileHeader
install                         ;a driver looks for its device here: CF set when there is none
        or a                    ;CF clear: QC installs the resident
        ret

        relocate_start
resident
        db #C9,0,0
        db #C9,0,0
        jp start
        db #C9,0,0
        jp read
        jp read
storageRow
        db "HEL","Hello "
        assert $-storageRow == driver.RowLength
start
        ld c,a                  ;A = 0; C is Use's byte, not needed here
        or a
        ret
read
        ld a,driver.ErrNoDisk
        scf
        ret
residentEnd
        relocate_end
residentRelocations
        relocate_table
        assert relocate_count < 256
fileEnd
        savebin "HELLO",file,fileEnd-file
