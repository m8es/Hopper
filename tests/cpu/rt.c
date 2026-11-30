#include "rt.h"
#ifdef HOST
#include <stdio.h>
void putch(int c){ putchar(c); }
#else
void putch(int c){ *(volatile unsigned char*)0xC0000000 = c; }
void *memcpy(void *d, const void *s, unsigned long n){ char *a=d; const char *b=s; while(n--) *a++=*b++; return d; }
void *memmove(void *d, const void *s, unsigned long n){ char *a=d; const char *b=s; if(a<b) while(n--) *a++=*b++; else while(n--) a[n]=b[n]; return d; }
void *memset(void *d, int c, unsigned long n){ char *a=d; while(n--) *a++=c; return d; }
void __aeabi_memcpy(void *d,const void*s,unsigned long n){memcpy(d,s,n);}
void __aeabi_memcpy4(void *d,const void*s,unsigned long n){memcpy(d,s,n);}
void __aeabi_memcpy8(void *d,const void*s,unsigned long n){memcpy(d,s,n);}
void __aeabi_memmove(void *d,const void*s,unsigned long n){memmove(d,s,n);}
void __aeabi_memset(void *d,unsigned long n,int c){memset(d,c,n);}
void __aeabi_memset4(void *d,unsigned long n,int c){memset(d,c,n);}
void __aeabi_memset8(void *d,unsigned long n,int c){memset(d,c,n);}
void __aeabi_memclr(void *d,unsigned long n){memset(d,0,n);}
void __aeabi_memclr4(void *d,unsigned long n){memset(d,0,n);}
void __aeabi_memclr8(void *d,unsigned long n){memset(d,0,n);}
unsigned long long __aeabi_llsl(unsigned long long v,int n){unsigned lo=v,hi=v>>32; if(n==0)return v; if(n>=32){hi=lo<<(n-32);lo=0;}else{hi=(hi<<n)|(lo>>(32-n));lo<<=n;} return ((unsigned long long)hi<<32)|lo;}
unsigned long long __aeabi_llsr(unsigned long long v,int n){unsigned lo=v,hi=v>>32; if(n==0)return v; if(n>=32){lo=hi>>(n-32);hi=0;}else{lo=(lo>>n)|(hi<<(32-n));hi>>=n;} return ((unsigned long long)hi<<32)|lo;}
long long __aeabi_lasr(long long v,int n){unsigned lo=v;int hi=v>>32; if(n==0)return v; if(n>=32){lo=hi>>(n-32);hi>>=31;}else{lo=(lo>>n)|((unsigned)hi<<(32-n));hi>>=n;} return ((long long)hi<<32)|lo;}
#endif
void puth(unsigned v){ for(int i=28;i>=0;i-=4) putch("0123456789abcdef"[(v>>i)&15]); }
void puth64(unsigned long long v){ puth(v>>32); puth((unsigned)v); }
void puts_(const char*s){ while(*s) putch(*s++); }
void line(const char*s, unsigned v){ puts_(s); putch(' '); puth(v); putch('\n'); }
unsigned udiv(unsigned a, unsigned b){ unsigned q=0,r=0; for(int i=31;i>=0;i--){ r=(r<<1)|((a>>i)&1); if(r>=b){r-=b;q|=1u<<i;} } return q; }
unsigned umod(unsigned a, unsigned b){ return a-udiv(a,b)*b; }
