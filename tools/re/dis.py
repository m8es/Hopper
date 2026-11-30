#!/usr/bin/env python3
import sys,subprocess,re,struct,bisect
d=open('/home/claude/re/vmlinux.bin','rb').read()
syms=[];names={}
for l in open('/home/claude/re/syms.txt'):
    a,t,n=l.split()[:3]; a=int(a,16); syms.append((a,n)); names.setdefault(n,a)
syms.sort(); addrs=[s[0] for s in syms]
def symof(a):
    i=bisect.bisect_right(addrs,a)-1
    if i<0: return hex(a)
    off=a-syms[i][0]
    return syms[i][1]+('+0x%x'%off if off else '')
def main():
    s=sys.argv[1]
    a=names[s] if s in names else int(s,16)
    if len(sys.argv)>2: n=int(sys.argv[2],0)
    else:
        i=bisect.bisect_right(addrs,a); n=min(addrs[i]-a,0x600) if i<len(addrs) else 256
        while i<len(addrs) and addrs[i]==a: i+=1
        n=min(addrs[i]-a,0x800)
    B=0xc0008000
    out=subprocess.run(['llvm-objdump','-D','--triple=armv7','--start-address=%d'%(a-B),'--stop-address=%d'%(a-B+n),'/home/claude/re/vmlinux.o'],capture_output=True,text=True).stdout
    for l in out.splitlines():
        m=re.match(r'^\s*([0-9a-f]+):\s+([0-9a-f]{8})\s+(.*)$',l)
        if not m: continue
        pc=int(m.group(1),16)+B; txt=m.group(3).replace('\t',' ')
        txt=re.sub(r'\s*<_binary[^>]*>','',txt)
        ann=''
        mm=re.search(r'@ 0x([0-9a-f]+)',txt)
        if mm:
            t=int(mm.group(1),16); v=struct.unpack_from('<I',d,t)[0]
            txt=txt[:mm.start()].rstrip()
            ann='  ; =0x%08x'%v
            if B<=v<0xc0600000:
                ann+=' '+symof(v)
                s=d[v-B:v-B+48]
                if len(s)>6 and all(32<=c<127 or c in(0,10) for c in s[:6]) and s[0]!=0: ann+=' "'+s.split(b'\0')[0].decode('latin1')[:44].replace('\n','\\n')+'"'
        else:
            mm=re.search(r'^(b[a-z]*)\s+0x([0-9a-f]+)',txt)
            if mm:
                t=int(mm.group(2),16)+B; txt='%s 0x%08x'%(mm.group(1),t); ann='  ; '+symof(t)
        print('%08x: %s%s'%(pc,txt,ann))
main()
