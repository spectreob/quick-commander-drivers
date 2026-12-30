; SPDX-License-Identifier: MIT (see LICENSE)
;
; Helpers for a QCD machine installer.
        macro match_tag first, second, third, rejectAt
        ld a,(de)
        cp first
        jr nz,rejectAt
        inc de
        ld a,(de)
        cp second
        jr nz,rejectAt
        inc de
        ld a,(de)
        cp third
        jr nz,rejectAt
        endm

        macro copy_turbo sourceAt, finishAt
        ex de,hl
        ld hl,sourceAt
        ld bc,finishAt-sourceAt
        ldir
        or a
        ret
        assert finishAt-sourceAt <= driver.MachineRoom
        endm
