import sys,bisect
syms=[]
for l in open('/home/claude/re/syms.txt'):
    a,t,n=l.split()[:3]; syms.append((int(a,16),n))
syms.sort(); A=[s[0] for s in syms]
rows=[]
for l in sys.stdin:
    if l.startswith('PROF'):
        _,pc,n=l.split(); pc=int(pc,16); i=bisect.bisect_right(A,pc)-1
        rows.append((int(n),'%08x %s'%(pc,syms[i][1] if pc>=0xc0000000 else 'user')))
for n,s in sorted(rows,reverse=True)[:25]: print(n,s)
