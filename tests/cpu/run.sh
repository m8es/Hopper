#!/bin/sh
# usage: run.sh test.c  -> runs all variants, compares to host
t=$1; b=$(basename $t .c)
cc -O1 -DHOST -ffp-contract=off -fno-strict-aliasing -o /tmp/$b.host $t rt.c -lm 2>/dev/null && /tmp/$b.host > /tmp/$b.ref
fail=0
for mode in "-marm" "-mthumb"; do for opt in -O0 -O1 -O2 -Os; do
  clang --target=armv7a-none-eabi -mcpu=cortex-a8 -mfpu=vfpv3 -mfloat-abi=softfp $mode $opt -ffp-contract=off -fno-strict-aliasing -fno-math-errno -ffreestanding -nostdlib -c $t -o /tmp/t.o 2>/tmp/cc.err || { echo "CC FAIL $mode $opt"; head -5 /tmp/cc.err; continue; }
  clang --target=armv7a-none-eabi -mcpu=cortex-a8 -mfpu=vfpv3 -mfloat-abi=softfp $mode $opt -ffreestanding -fno-builtin -nostdlib -c rt.c -o /tmp/rt.o
  clang --target=armv7a-none-eabi -c start.S -o /tmp/start.o
  ld.lld -T link.ld /tmp/start.o /tmp/t.o /tmp/rt.o -o /tmp/t.elf 2>/tmp/ld.err || { echo "LD FAIL $mode $opt"; head -5 /tmp/ld.err; continue; }
  llvm-objcopy -O binary /tmp/t.elf /tmp/t.bin
  /tmp/armtest /tmp/t.bin > /tmp/$b.out 2>/tmp/$b.err
  if cmp -s /tmp/$b.out /tmp/$b.ref; then echo "PASS $b $mode $opt $(cat /tmp/$b.err)"; else echo "FAIL $b $mode $opt"; diff /tmp/$b.out /tmp/$b.ref | head -8; fail=1; fi
done; done
exit $fail
