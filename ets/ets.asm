; SPDX-License-Identifier: MIT (see LICENSE)
;
; TS-Conf's SYSCONFIG sets the clock and cache together.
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
        match_tag "E", "T", "S", refuse
allowed equ $+1
        ld a,0
        and driver.MaySwitch
        jr z,keepSpeed
        ld a,c                  ;installed at 14 MHz too: A = 2 takes a plugin's graphics off for a question
        cp residentEnd-resident
        jr c,refuse
        ld e,b
        ld bc,#EFF7
        ld a,#90
        out (c),a               ;open the CMOS
        ld b,#DF
        ld a,#B3
        out (c),a               ;TS-BIOS cache setting
        ld b,#BF
        in d,(c)
        ld b,#EF
        ld a,#10
        out (c),a               ;close the CMOS
        ld a,d
        and 1                   ;an absent clock reads #FF, cache on
        add a,a
        add a,a
        or 2
        ld (speedMask),a
        ld (speedOperand),a
        ld a,e
        dec a
        jr nz,notSeven
        ld de,#00AC             ;XOR H; NOP
        ld (combineSpeed),de
        jr copyResident
notSeven
        dec a
        jr nz,copyResident
        ld de,#00DE             ;SBC A,0
        ld (speedArithmetic),de
copyResident
        copy_turbo resident, residentEnd
refuse
        scf
        ret
keepSpeed                       ;SysConfig stays as it is
        ld a,c
        cp screenEnd-screenOnly
        jr c,refuse
        copy_turbo screenOnly, screenEnd

; H is 0 and C #AF: the graphics' offsets and VConfig at 0, VPage the Spectrum's screen.
        macro spectrum_screen
        ld b,5
        ld a,b
.zeroPort
        out (c),h
        djnz .zeroPort
        out (c),h
        inc b
        out (c),a
        ret
        endm

resident
        rrca                    ;H = 0, #80, 1 or #81 by mode; CF for 1 and 3
        ld h,a
        cpl
speedArithmetic
speedOperand equ $+1
        adc a,0                 ;add cache+2, or subtract the carry when startup is 14 MHz
combineSpeed
speedMask equ $+1
        and 0                   ;mask to 0/14 MHz and cache, or XOR H when startup is 7 MHz
        ld bc,#20AF             ;SysConfig
        out (c),a
        dec h
        ret nz
        spectrum_screen
residentEnd
screenOnly
        sub 2
        ret nz
        ld h,a
        ld c,#AF
        spectrum_screen
screenEnd
fileEnd
        savebin "ETS",file,fileEnd-file
