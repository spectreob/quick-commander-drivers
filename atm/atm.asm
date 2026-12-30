; SPDX-License-Identifier: MIT (see LICENSE)
;
; ATM2 and BaseConf switch turbo through #77, which also controls the video mode.
; Without TR-DOS, BaseConf uses the 7 MHz latch in #EFF7 and has no video modes.
        device noslot64k
        include "../driver.asm"
        include "../machine.inc"
        org driver.FileAt
file
        db "QCD",0,driver.Machine
        dw fileEnd-file
        db 0,0,0
        assert $ == driver.FileAt+driver.FileHeader
install                         ;the first letter of ATM and the second of EBC are no other machine's
        and driver.MaySwitch
        or b
        ld b,a                  ;bits 0 and 1 the startup speed, bit 2 MaySwitch
        ld a,(de)
        cp "A"
        jr z,atmTurbo
        inc de
        ld a,(de)
        cp "B"
        jr z,baseConf
refuse
        scf
        ret

atmTurbo
        ld a,ixh
        or ixl
        jr z,refuse
        ld a,b
        and 3
        jr z,videoInstall
        jr videoFast

baseConf
        ld a,ixh
        or ixl
        jr z,baseConfLatch
        push bc
        call readConfig
        ld (readVideoLatch),a
        bit 4,b
        pop bc
        jr nz,baseConfVideo
        ld a,b
        and driver.MaySwitch    ;the latch is for a speed that changes
        ld (baseConfTwoPorts),a
baseConfVideo
        bit 1,b
        jr z,videoInstall
videoFast
        ld de,#02D6             ;SUB 2; NOP distinguishes startup/maximum from 3.5 MHz
        ld (videoDecode),de
        xor a
        ld (videoDecode+2),a
        ld a,ModeSpectrum+8
        ld (spectrumMode),a
videoInstall
        bit 2,b
        jr nz,videoPlace
        ld de,#02EE             ;XOR 2; RET NZ: the Spectrum's screen alone, the speed as it is
        ld (videoDecode),de
        ld a,#C0
        ld (videoDecode+2),a
videoPlace
        push hl
        ld b,0
        add hl,bc
        ld (videoShadow),hl
        pop hl
        ld (videoGateway),ix
baseConfTwoPorts equ $+1
        ld a,0
        or a
        ld de,videoApply
        ld a,videoEnd-videoApply
        jr z,place
        ld de,latchAndVideo
        ld a,videoEnd-latchAndVideo
; The resident of A bytes from DE to HL, C the room.
place
        ld b,a
        ld a,c
        cp b
        ret c
        ld c,b
        ld b,0
        ex de,hl
        ldir
        or a
        ret

baseConfLatch
        ld a,b                  ;the #77 turbo bit cannot be changed here; the speed is all there is
        and driver.MaySwitch|2
        cp driver.MaySwitch
        jr nz,refuse
        push bc
        call readConfig
        ld (readLatch),a
        ld a,b
        and #10
        ld (startupLatch),a
        pop bc
        ld de,latchApply
        ld a,latchEnd-latchApply
        jr place

; The live configuration is at #xxBD on newer firmware and #xxBE on older firmware: A the port, B its latch.
readConfig
        ld bc,#8BBD
        in a,(c)
        inc a
        jr nz,readLive
        inc c
readLive
        ld a,c
        ld b,#0B
        in b,(c)
        ret
        assert videoEnd-latchAndVideo <= driver.MachineRoom && latchEnd-latchApply <= driver.MachineRoom

; The #77 value is the host's shadow. A = 2 puts the Spectrum's mode in it.
ModeSpectrum    equ #A3
latchAndVideo                   ;when the startup latch's D4 is clear, #77 alone selects 7 or 14 MHz
        ld h,a
        cp driver.TurboExact
        ld a,#0B
readVideoLatch equ $+1
        in a,(#BE)
        res 4,a
        jr nz,writeVideoLatch
        set 4,a
writeVideoLatch
        ld bc,#EFF7
        out (c),a
        ld a,h
videoApply
videoShadow equ $+1
        ld hl,0
videoDecode
        dec a
        cp 1                    ;CF: turbo; Z: the Spectrum's screen
        ld a,(hl)
        res 3,a
        jr nc,videoSpeed
        set 3,a
videoSpeed
        jr nz,videoMode
spectrumMode equ $+1
        ld a,ModeSpectrum
videoMode
        ld (hl),a
        ld bc,#FF77
        ld hl,#2A53             ;TR-DOS OUT (C),A
videoGateway equ $+1
        jp 0
videoEnd

latchApply
        ld h,a
        ld a,#0B
readLatch equ $+1
        in a,(#BE)
        res 4,a
        dec h
        jr z,latchSpeed         ;A = 1: 7 MHz
        dec h
        dec h
        jr nz,latchStartup
        set 4,a                 ;A = 3: 3.5 MHz
        jr latchSpeed
latchStartup
startupLatch equ $+1
        or 0
latchSpeed
        ld bc,#EFF7
        out (c),a
        ret
latchEnd
fileEnd
        savebin "ATM",file,fileEnd-file
