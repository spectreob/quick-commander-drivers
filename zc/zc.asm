; SPDX-License-Identifier: MIT (see LICENSE)
;
; The SD card in a Z-Controller's slot, a block device of driver.asm: SDSC, SDHC and SDXC cards and MMC.
;
; The controller: #77 selects the card (bit 1 0) and powers it (bit 0, always on here), #57 is its data. An OUT to
; #57 sends a byte. An IN gives the byte of the exchange before and starts the next one, sending #FF; an emulator may
; give the reply's next byte at once. The driver works with both: it takes bytes by IN alone and sends them by OUT
; alone, so a run of INs gives the card's bytes in order.
;
; An adapter on a microcontroller may now and then take one IN for two, mostly the one that gives #FF: the card's next
; byte is lost. A lost answer leaves the card with a block to send or waiting for a block to write, whatever the select
; line says; a byte lost in a block moves the rest. So the card is brought back to its commands after a refusal
; (restAll) and the operation is done again, and a block that has #FF for its CRC's end is read again.
;
; A card busy writing holds the line at 0, up to half a second by its standard. It gets neither a command nor a block
; then. One that is busy past Wait's limit is given up at once and left selected: the next Command sees its 0.
;
; Only single blocks are read and written (CMD17, CMD24): not every emulator's card knows more.
        module zc

; The device's entries (driver.asm). In QC, volume 4 uses the second slot. The device's byte is Blocks.
SecondVolume    equ 4
Device
        db z80.Ret              ;Init
crcNone
        db 0,0                  ;the CRCs of #FFFF in a row, up to 255
        db z80.Ret,0,0          ;(reserved)
        jp start
        jp use
        jp read
        jp write
        assert $-Device == driver.End

        ifndef FAT_DIVMMC
SelectPort      equ #77
SelectOn        equ #01
selectOff       equ #03
DataPort        equ #57
        else                    ;QC's test build: the same card on a DivMMC's ports
SelectPort      equ #E7
SelectOn        equ #FE
selectOff       equ #FF
DataPort        equ #EB
        endif
Cmd             equ #40         ;a command's first byte is this and its number

use
        ifdef SECOND_ZC
        push af
        endif
        ld a,c
        ld (Blocks),a
        ifdef SECOND_ZC
        pop af
selectVolume
        cp SecondVolume
        sbc a,a
        and SelectOn^#0B
        xor #0B                 ;#0B releases slot 1 and selects slot 2
        ld (selectCard),a
        endif
        ret

; start: out C the card's Blocks; CF, A an error, C lost. Spoils AF, B, DE, HL.
start
        ifdef SECOND_ZC
        call selectVolume
        endif
; Init starts the card. One that works already (CMD58 answers 0 and CMD16 is taken) is left as it is: under esxDOS it
; may be the card esxDOS works with. Some emulators answer CMD58 with 0 before the start too, and refuse CMD16.
; Out: CF, A an error. Spoils AF, BC, DE, HL.
Init
        call restSent           ;the rest of a block that a reset stopped: its zeros would pass for answers
        ret z                   ;the line stays 0
        sbc a,a                 ;(CF, #FF)
        ld (Blocks),a           ;neither of its values: sized asks twice at least
        call sized
        jr z,initDone           ;(NC)
        call restSent           ;the card not selected, with Command 80 clocks before the first CMD0
idleTry                         ;B is 0: 256 tries, a card just powered may miss the first
        push bc
        ld a,Cmd+0
        call Command
        pop bc
        dec a
        jr z,idle
        djnz idleTry
startFailed
        ld h,driver.ErrNoDisk
        jr restSent
idle
        ld hl,#01AB             ;2.7-3.6 V and a pattern that gives CMD8 the CRC of CMD0
        ld a,Cmd+8
        call Command
        ld h,e
        ld l,e
        bit 2,a
        jr nz,operate           ;illegal: a card of version 1, or an MMC
        ld d,#40                ;the card may have block addresses (HCS)
operate
        ld b,#90                ;37 000 tries: over a second at 28 MHz too, as long as a card may take
operateNext
        push bc
        push de
        ld d,h                  ;only ACMD41 has an argument
        ld a,Cmd+55
        call Command
        pop de
        ld a,Cmd+41
        call Command
        cp 5
        jr nz,operated
        ld a,Cmd+1              ;ACMD41 is illegal: an MMC
        call Command
operated
        pop bc
        or a
        jr z,ready
        dec bc
        ld a,b
        or c
        jr nz,operateNext       ;(else sized fails too)
ready
        ld d,h
        call sized
initDone
        jr c,startFailed        ;NC, NZ: CMD16's answer lost. The card is ready and has taken it
        ld a,(Blocks)
        ld c,a
        jp End                  ;(NC)

; ask sends command A with argument DEHL. An error: the caller's return address is dropped, the operation ends here.
; Out: C the data port. Keeps DE, HL. Spoils AF, B.
ask
        call Command
        ret z
        pop hl
; Rejected: R1 is A, not 0: #FF no answer in time, else the card's error.
Rejected
        inc a
        jr nz,Refused
failed
        ld h,driver.ErrNoDisk
        db #11                  ;LD DE,nn over the next instruction
Refused
        ld h,driver.ErrCard
; restAll brings the card back to its commands. A card waiting for a block to write gets one of #FF (INs send it; the
; next try writes the block's own bytes), the rest of a block being sent is taken, a card busy writing is waited for.
; Out: CF, NZ, A was H, C the data port, DE and HL 0. A card busy too long: as Wait's. Spoils B.
; restSent, for the start, sends no token: the block a card waits for then is another program's, and #FF there might
; be the end of a file or of the FAT. Such a card gives no answer till its power is off.
restAll
        ld a,#FE                ;the block's token, no command
        out (c),a
restSent
        ifdef SECOND_ZC
        ld a,(selectCard)
        else
        ld a,SelectOn
        endif
        out (SelectPort),a
        ld bc,DataPort          ;B is 0
        ld l,b
rest
        in f,(c)
        in f,(c)
        in f,(c)
        djnz rest
        ifndef FAT_DIVMMC
        call Wait
        else                    ;ZEsarUX's DivMMC gives 0 till a command is sent: no sign of a busy card
        or c                    ;NZ
        endif
        call Deselect           ;(keeps NZ)
        ld a,h
        ld d,l
        ld e,l
        ld h,l
        scf
        ret

; Wait takes the card's bytes while they are L: #FF till a token, 0 while the card is busy. It waits 4.5 s at 3.5 MHz
; and 0.56 s at 28: a card answers a read in 100 ms, a write in 500 at most. Out: NZ, A the byte. None in time: the
; caller's return address is dropped, CF, Z, driver.ErrNoDisk, which operation doesn't try again, and the card stays
; selected. WaitAnswer: L is #FF. Spoil AF, B, DE.
WaitAnswer
        ld l,#FF
Wait
        ld de,#0700             ;x 256 INs of 34 T-states
waitNext
        in a,(c)
        cp l
        ret nz
        djnz waitNext
        dec de
        ld a,d
        or e
        jr nz,waitNext
        pop hl
        ld a,driver.ErrNoDisk
        scf
        ret

write
        call operation
        ld a,Cmd+24
        call ask
        ld a,#FE                ;the block's token
        out (c),a
moveWrite equ $
        ld hl,(at)
        ld b,0
        otir
        otir
        out (c),a               ;the CRC: any, the card does not check it
        out (c),a
response                        ;the data response comes at once. Lost, with no 0 after it: 256 tries (B is 0)
        in a,(c)
        inc a
        jr nz,responded
        djnz response
responded
        and #1F
        sub 5+1
        jr nz,Refused           ;not written, or the response is lost
        ld l,a                  ;0
        call Wait               ;the card is busy
        jr Deselect
read
        call operation
        ld a,Cmd+17
        call ask
        call WaitAnswer
        sub #FE                 ;the block's token
        jr nz,Refused           ;an error token
moveRead equ $
at equ $+1
        ld hl,0                 ;operation's
        ld b,a                  ;0
        inir
        inir
        in e,(c)                ;its CRC
        in d,(c)
        ld hl,crcNone
        ld a,d
        and e                   ;(NC)
        inc a
        jr z,noCrc
        ld (hl),b               ;0
        inc d
        jr nz,Deselect
; The CRC ends with #FF: so it is, or a byte is lost, the block's last one is the CRC's first and #FF came after it. A
; block of many #FF loses one often and the same way each time, so the same CRC twice proves nothing: the block is
; read again till a CRC that ends otherwise, or till so few tries are left (operation's B) that a loss each time is
; past belief. #FFFF is no CRC at all from a card that sends none, as an emulator's may, or a loss in a block whose
; CRC does end with #FF: believed the sooner, the more of them came with no other CRC between. So a card with no CRC
; has its first blocks read again and again, the next ones once.
        ld a,Tries-SuspectTries+1
        jr suspectLimit
noCrc
        ld a,(hl)
        inc a
        jr z,Deselect           ;255 of them and more
        ld (hl),a
suspectLimit
        ld hl,7                 ;operation's B
        add hl,sp
        cp (hl)                 ;CF: read it again
End                             ;after no INIR: it spoils CF
; Deselect ends an operation: the card not selected, then 8 clocks for it to let the line go. Spoils A alone.
Deselect
        ld a,selectOff
        out (SelectPort),a
        in a,(DataPort)
        ret

; operation does what follows its call for block BC:DE and the place HL, up to Tries times while it gives CF and NZ.
; Out: CF, A the last error. Spoils AF, BC, DE, HL.
Tries           equ 24
SuspectTries    equ 12          ;a CRC ending with #FF is believed from this reading on
operation
        ld (at),hl
        pop hl
        ld (operationAt),hl
        ex de,hl
        ld d,b
        ld e,c                  ;DEHL the block's number
; Blocks: not 0 on a card of block addresses (SDHC, SDXC), 0 on one of byte addresses.
Blocks equ $+1
        ld a,0
        or a
        jr nz,addressed
        add hl,hl               ;x 512: x 2, then a byte up
        rl e
        ld d,e
        ld e,h
        ld h,l
        ld l,a
addressed
        ld b,Tries
operationNext
        push bc
        push hl
        push de
operationAt equ $+1
        call 0
        pop de
        pop hl
        pop bc
        ret nc
        ret z                   ;no answer in time
        djnz operationNext
        ret

; sized asks how the card is addressed (CMD58, the bit CCS: Blocks) till an answer is the same as the one before: with
; R1 lost, the answer's last byte passes for it and a card of block addresses for one of byte addresses. Then it sets
; the blocks' length (CMD16), which a card of block addresses takes too. An MMC may have no CMD58: byte addresses then.
; DEHL is 0 at the call. Out: CF, NZ no answer or not started yet; NC: Z the length is set, NZ CMD16 refused or its
; answer lost. Spoils AF, B, HL.
sized
        ld a,Cmd+58
        call Command
        and #FB                 ;an MMC's "illegal"
sizedNo
        neg
        ret c
        in a,(c)                ;the top byte of its answer (an MMC's: #FF)
        inc a
        and #40
        ld hl,Blocks
        cp (hl)
        ld (hl),a
        ld h,e
        ld l,e
        jr nz,sized
        ld h,high driver.BlockSize
        assert low driver.BlockSize == 0
        ld a,Cmd+16
; Command sends command A with argument DEHL (D the top byte) and takes R1. The bytes the card had left of its last
; reply are taken before, then the card is deselected and selected again. The CRC is right for CMD0 and CMD8 #1AB, the
; card does not check the others'. A card left selected by Wait that still gives 0 gets nothing.
; Out: A R1, Z if it is 0; #FF, NZ: none in 16 bytes; CF, NZ: busy. C the data port. Keeps DE, HL, and CF but
; when busy. Spoils B.
Command
        ld bc,8*256+DataPort
commandDrain
        in f,(c)
        djnz commandDrain
        ifndef FAT_DIVMMC       ;(as in restSent)
        jr z,sizedNo            ;CF, NZ
        endif
        push af
        call Deselect
        ifdef SECOND_ZC
selectCard equ $+1
        endif
        ld a,SelectOn
        out (SelectPort),a
        pop af
        out (c),a
        out (c),d
        out (c),e
        out (c),h
        out (c),l
        ld a,#95
        out (c),a
        ld b,16
r1
        in a,(c)                ;R1's top bit is 0
        ret p
        djnz r1
        ret

        endmodule
