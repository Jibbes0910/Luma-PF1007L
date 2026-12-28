#include "textflag.h"

// 32 packed BGRA bytes per iteration. Go's ARM assembler lacks NEON
// mnemonics. The corresponding ARMv7 instructions follow each encoding.
// Call only with n > 0, divisible by 32, and weights in [1,255].
TEXT ·mixNEON(SB),NOSPLIT,$0-24
 MOVW dst+0(FP), R0
 MOVW a+4(FP), R1
 MOVW b+8(FP), R2
 MOVW n+12(FP), R3
 MOVW inverse+16(FP), R4
 MOVW weight+20(FP), R5
 WORD $0xeec64b10 // vdup.8 d6, r4
 WORD $0xeec75b10 // vdup.8 d7, r5
loop:
 WORD $0xf421020d // vld1.8 {d0-d3}, [r1]!
 WORD $0xf422820d // vld1.8 {d8-d11}, [r2]!
 WORD $0xf3c00c06 // vmull.u8 q8,d0,d6
 WORD $0xf3c12c06 // vmull.u8 q9,d1,d6
 WORD $0xf3c24c06 // vmull.u8 q10,d2,d6
 WORD $0xf3c36c06 // vmull.u8 q11,d3,d6
 WORD $0xf3c80807 // vmlal.u8 q8,d8,d7
 WORD $0xf3c92807 // vmlal.u8 q9,d9,d7
 WORD $0xf3ca4807 // vmlal.u8 q10,d10,d7
 WORD $0xf3cb6807 // vmlal.u8 q11,d11,d7
 WORD $0xf2880830 // vshrn.i16 d0,q8,#8
 WORD $0xf2881832 // vshrn.i16 d1,q9,#8
 WORD $0xf2882834 // vshrn.i16 d2,q10,#8
 WORD $0xf2883836 // vshrn.i16 d3,q11,#8
 WORD $0xf400020d // vst1.8 {d0-d3}, [r0]!
 SUB.S $32, R3
 BNE loop
 RET
