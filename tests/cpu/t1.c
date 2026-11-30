#include "rt.h"
typedef unsigned u32; typedef unsigned long long u64; typedef int s32; typedef long long s64;
static u32 seed=12345;
static u32 rnd(void){ seed^=seed<<13; seed^=seed>>17; seed^=seed<<5; return seed; }
struct S { signed char a; unsigned char b; short c; unsigned short d; int e; long long f; unsigned g:5; int h:11; unsigned i:16; float x; double y; };
static struct S arr[64];
static u32 crc32(const unsigned char*p,int n){ u32 c=~0u; while(n--){ c^=*p++; for(int k=0;k<8;k++) c=(c>>1)^(0xEDB88320&-(c&1)); } return ~c; }
static void sort(int *a,int n){ for(int i=1;i<n;i++){int v=a[i],j=i-1; while(j>=0&&a[j]>v){a[j+1]=a[j];j--;} a[j+1]=v;} }
static int fib(int n){ return n<2?n:fib(n-1)+fib(n-2); }
__attribute__((noinline)) static u32 sw(u32 x){ switch(x&15){case 0:return x+1;case 1:return x*3;case 2:return x>>3;case 3:return x^0x55;case 4:return ~x;case 5:return x<<7;case 6:return x-9;case 7:return x|0xf0f0;case 8:return x&0x1234567;case 9:return x+x;case 10:return x*x;case 11:return -x;case 12:return x>>1;case 13:return x<<1;default:return x^(x>>16);} }
__attribute__((noinline)) static s32 sat8(s32 x){ return x>127?127:x<-128?-128:x; }
int main(void){
  u32 h=0; u64 h64=0x0123456789abcdefULL; s64 sh=-77;
  for(int i=0;i<20000;i++){
    u32 a=rnd(), b=rnd(); s32 sa=a, sb=b;
    h = h*31 + (a+b); h ^= a-b; h += a*b; h ^= (a>>(b&31)) | (a<<((32-(b&31))&31));
    h += (u32)(sa>>(b&31)); h ^= (a<b) + (sa<sb)*2 + (a<=b)*4 + (sa>=sb)*8 + (a==b)*16;
    h += __builtin_clz(a|1) + __builtin_ctz(b|0x80000000) + __builtin_popcount(a);
    h ^= __builtin_bswap32(a) + (unsigned short)__builtin_bswap16(b);
    h64 = h64*6364136223846793005ULL + ((u64)a<<32|b); h64 ^= h64>>(a&63); h64 += (u64)a*b; 
    sh = sh*3 + (s64)sa*sb; sh ^= sh>>(b&31); sh -= (s64)sa<<(a&15);
    h ^= (u32)(h64>>32) + (u32)sh; h += sw(a) ^ sat8(sb>>20) ; h += udiv(a, (b>>16)|1) + umod(b, (a>>20)|3);
    h += (a&b) | (a&~b) ^ (a|~b); h += (sa > 0 ? sa : -sa) & 0xffff; h ^= (u32)((signed char)a) + (u32)((short)b) + (unsigned char)(a>>8) + (unsigned short)(b>>8);
    h += ((s64)sa*sb)>>32; h ^= (u32)(((u64)a*b)>>32) ; h += (a>>5&1)? b : ~b; h+= (a + (b>>3)) ^ (a - (b<<5)) ^ (a & (b>>(a&7)));
  }
  line("int", h); puts_("h64 "); puth64(h64); putch('\n'); puts_("sh "); puth64(sh); putch('\n');
  for(int i=0;i<64;i++){ struct S*s=&arr[i]; u32 r=rnd(); s->a=r; s->b=r>>8; s->c=r>>16; s->d=r>>3; s->e=r*7; s->f=(s64)(s32)r*(s32)rnd(); s->g=r; s->h=r>>5; s->i=r>>9; s->x=(float)(s32)r*0.001f; s->y=(double)r*1.5; }
  u32 m=0; for(int i=0;i<64;i++){ struct S*s=&arr[(i*7)&63]; m=m*33 + s->a + s->b*3 + s->c*5 + s->d*7 + s->e + (u32)(s->f>>13) + s->g + s->h + s->i; s->h+=i; s->g^=i; m^=s->h*s->g; }
  line("struct", m); line("crc", crc32((unsigned char*)arr, sizeof arr));
  static int v[300]; for(int i=0;i<300;i++) v[i]=(int)rnd()>>8; sort(v,300); u32 sv=0; for(int i=0;i<300;i++) sv=sv*17+v[i]; line("sort", sv);
  line("fib", fib(20));
  static unsigned char buf[1024]; for(int i=0;i<1024;i++) buf[i]=rnd(); 
  u32 un=0; for(int i=0;i<1000;i++){ un+=*(u32*)(buf+i); un^=*(unsigned short*)(buf+i+1); *(u32*)(buf+((i*13)&1019))=un; *(short*)(buf+((i*7)&1021))=un>>3; } line("unal", un);
  /* float */
  float f=1.0f; double d=1.0; u32 fh=0;
  for(int i=1;i<5000;i++){ u32 r=rnd(); float a=(float)(s32)(r>>8)*0.37f + 1.0f; double b=(double)(s32)r*1e-3 + 0.5;
    f = f*0.99f + a/ (float)i - (float)b*0.001f; d = d*0.999 + b*a - d/(double)(i+1); 
    if (a>(float)b) f+=1.5f; else d-=0.25; if (d<0) d=-d; if (f!=f) f=0;
    fh += (u32)(s32)(a*3.7f) + (u32)(b<0?-b:b) + (s32)(f>1e9f?1e9f:f<-1e9f?-1e9f:f) ; {float pa=a<0?-a:a; if(pa>4000000.0f)pa=4000000.0f; fh ^= (u32)(unsigned)(pa*1000.0f); unsigned short us=(unsigned short)(unsigned)(pa*0.01f); fh+=us;} fh += (s32)__builtin_sqrtf(a) + (s32)(__builtin_sqrt(b<0?-b:b)*100.0);
    fh += (a<f) + (b>=d)*2 + (a==a)*4;  float g=(float)(unsigned)r; fh ^= (u32)(g*0.5f); double g2=(double)r*0.3; fh += (u32)g2; }
  union{float f;u32 u;}uf; uf.f=f; union{double d;u64 u;}ud; ud.d=d;
  line("f", uf.u); puts_("d "); puth64(ud.u); putch('\n'); line("fh", fh);
  return 0;
}
