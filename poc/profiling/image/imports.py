import pathlib
def leb(d,i):
    r=s=0
    while True:
        b=d[i]; i+=1; r|=(b&127)<<s; s+=7
        if b<128: return r,i
def imports(p):
    d=p.read_bytes(); i=8
    while i<len(d):
        k=d[i]; n,i=leb(d,i+1)
        if k==2:
            c,j=leb(d,i); out=[]
            for _ in range(c):
                l,j=leb(d,j); j+=l; l,j=leb(d,j); out.append(d[j:j+l].decode()); j+=l; j+=1; _,j=leb(d,j)
            return out
        i+=n
    return []
W=pathlib.Path('/tmp/work'); bad=0; names=sorted((W/'off').glob('*.wasm'))
for p in names:
    a,b=imports(p),imports(W/'on'/p.name); extra=set(b)-set(a)
    if extra or set(a)!=set(b): print(p.name,'added',extra,'missing',set(a)-set(b)); bad+=bool(extra)
print(len(names),'modules,',bad,'with an added import')
import collections; z=collections.defaultdict(list)
for p in names: z[p.name.split('.')[1]].append(((W/'on'/p.name).stat().st_size-p.stat().st_size,p.stat().st_size))
for k,v in z.items(): print(k,'size change',min(v),max(v))
