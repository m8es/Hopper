#!/bin/sh
# show the "business end" of prototype functions: lines after the last printk call
for f in "$@"; do echo "== $f"; ./dis.py $f 2>/dev/null | awk '/; printk/{buf=""; next} {buf=buf $0 "\n"} END{printf "%s", buf}' | grep -vE "^[0-9a-f]+: (andgt|subgt|eorsgt|ldrdgt|strhgt|ldrhtgt|eorhi|strdgt|rscgt|tstgt|.*<unknown>|andeq|mulgt|ldrshgt|strbgt)" | head -${N:-22}; done
