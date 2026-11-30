import struct,sys
d=open('vmlinux.bin','rb').read()
n=len(d)//4
w=struct.unpack('<%dI'%n,d[:n*4])
best=(0,0);i=0
while i<n:
    if 0xc0000000<=w[i]<0xc1000000:
        j=i
        while j+1<n and w[j+1]>=w[j] and w[j+1]<0xc1000000 and w[j+1]>=0xc0000000: j+=1
        if j-i>best[0]: best=(j-i+1,i)
        i=j+1
    else: i+=1
cnt,start=best
print('addr table at',hex(start*4),'count',cnt,file=sys.stderr)
p=(start+cnt)*4
# find num_syms
while struct.unpack_from('<I',d,p)[0]==0: p+=4
num=struct.unpack_from('<I',d,p)[0]; print('num',num,file=sys.stderr)
addrs=w[start+cnt-num:start+cnt]
p+=4
while d[p]==0: p+=1
names_off=p
# walk names
q=p; offs=[]
for k in range(num):
    offs.append(q); q+=d[q]+1
q=(q+3)&~3
markers=q
q+=((num+255)//256)*4
while d[q]==0: q+=1
# token table
tt=q; toks=[]
for k in range(256):
    e=d.index(b'\0',q); toks.append(d[q:e].decode('latin1')); q=e+1
out=open('syms.txt','w')
for k in range(num):
    o=offs[k]; l=d[o]; s=''.join(toks[b] for b in d[o+1:o+1+l])
    out.write('%08x %s %s\n'%(addrs[k],s[0],s[1:]))
