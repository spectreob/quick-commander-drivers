; SPDX-License-Identifier: MIT (see LICENSE)
;
; A minimal machine driver. Its resident accepts all four modes without touching hardware.
        device noslot64k
        include "../driver.asm"
        org driver.FileAt
file
        db "QCD",0,driver.Machine
        dw fileEnd-file
        db 0,0,0
        assert $ == driver.FileAt+driver.FileHeader
install
        ld a,b
        or a
        jr nz,refuse
        ld a,c
        cp residentEnd-resident
        jr c,refuse
        ld a,(de)
        cp "P"
        jr nz,refuse
        inc de
        ld a,(de)
        cp "E"
        jr nz,refuse
        inc de
        ld a,(de)
        cp "N"
        jr nz,refuse
        ex de,hl
        ld hl,resident
        ld bc,residentEnd-resident
        ldir
        or a
        ret
refuse
        scf
        ret

resident
        or a
        ret
residentEnd
fileEnd
        savebin "HELLOM",file,fileEnd-file
