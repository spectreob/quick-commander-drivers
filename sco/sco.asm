; SPDX-License-Identifier: MIT (see LICENSE)
;
; Scorpion Turbo+ uses reads to switch speed and writes to page memory.
        device noslot64k
        include "../driver.asm"
        include "../machine.inc"
        org driver.FileAt
file
        db "QCD",0,driver.Machine
        dw fileEnd-file
        db 0,0,0
        assert $ == driver.FileAt+driver.FileHeader
install
        ld (allowed),a
        match_tag "S", "C", "O", refuse
allowed equ $+1
        ld a,0
        and driver.MaySwitch
        jr z,refuse             ;the speed is all the driver has
        ld a,b
        or a
        ld a,#1F
        jr z,saveSpeed
        ld a,#7F
saveSpeed
        ld (startupPort),a
        ld a,c
        cp residentEnd-resident
        jr c,refuse
        copy_turbo resident, residentEnd
refuse
        scf
        ret

resident
startupPort equ $+2
        ld bc,#1FFD
        dec a
        jr z,turboPort
        dec a
        dec a
        jr nz,selectSpeed
        ld b,#1F
        jr selectSpeed
turboPort
        ld b,#7F
selectSpeed
        in a,(c)
        ret
residentEnd
fileEnd
        savebin "SCO",file,fileEnd-file
