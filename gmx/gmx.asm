; SPDX-License-Identifier: MIT (see LICENSE)
;
; The GMX control port combines turbo, ROM selection and graphics.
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
        bit 0,a
        jr z,refuse
        ld (allowed),a
        and #F8
        ld (savedMode),a
        match_tag "G", "M", "X", refuse
allowed equ $+1
        ld a,0
        and driver.MaySwitch
        jr nz,checkRoom
        ld (turboBit),a         ;A = 1 and 3 as 0: the saved speed
        ld (exactTest),a        ;NOP: RES comes with Z, on 0
checkRoom
        ld a,c                  ;installed at 7 MHz too: A = 2 takes the graphics off for a question
        cp residentEnd-resident
        jr c,refuse
        copy_turbo resident, residentEnd
refuse
        scf
        ret

resident
        ld bc,#7EFD
        sub 2
        ld h,a
        jr z,selectMode         ;the Spectrum's screen at the startup speed: the saved mode
        rrca
turboBit equ $+1
        and #80                 ;turbo for A = 1
        ld l,a
        in a,(c)
        and 8                   ;the live graphics bit stays
        or l
selectMode
savedMode equ $+1
        or 0
exactTest
        dec h                   ;A = TurboExact before SUB 2
        jr nz,writeMode
        res 7,a
writeMode
        out (c),a
        ret
residentEnd
fileEnd
        savebin "GMX",file,fileEnd-file
