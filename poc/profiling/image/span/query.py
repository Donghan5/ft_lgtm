import json,re,sys,urllib.request,urllib.parse
G='http://127.0.0.1:13000/api/datasources/proxy/uid/tempo'
get=lambda u: json.load(urllib.request.urlopen(urllib.request.Request(G+u,headers={'Accept':'application/json'}),timeout=20))
val=lambda v: [val(x) for x in v['arrayValue']['values']] if 'arrayValue' in v else next(iter(v.values()))
ok=0; rows=re.findall(r'^([0-9a-f]{32}) (\S+) (\{.*\})$',open(sys.argv[1]).read(),re.M)
for t,m,r in rows:
    r=json.loads(r); d=get('/api/v2/traces/'+t); d=d.get('trace',d)
    a={x['key']:val(x['value']) for rs in d.get('resourceSpans',d.get('batches',[])) for ss in rs['scopeSpans'] for s in ss['spans'] for x in s['attributes']}
    want={'profile.cpu_time_ms':r['CPUMicros']/1000,'profile.samples':r['Samples'],'profile.memory.peak_bytes':r['PeakMemory'],'profile.memory.grown_bytes':r['PeakMemory']-r['InitialMemory']}
    if r['Counted']: want|={'profile.allocations.count':r['Allocations'],'profile.allocations.requested_bytes':r['AllocatedBytes']}
    same=all(float(a[k])==float(v) for k,v in want.items()); ok+=same
    print('OK ' if same else 'BAD',m,a.get('profile.hot_functions'),a['profile.status'],a.get('profile.allocations.count','(no allocation attributes)'))
print(ok,'of',len(rows),'traces match through Grafana')
q=urllib.parse.quote('{ name = "execution" && span.profile.cpu_time_ms > 200 }')
r=get('/api/search?q='+q); print('TraceQL cpu > 200 ms:',len(r['traces']))
q=urllib.parse.quote('{ span.profile.allocations.count > 1000 }')
r=get('/api/search?q='+q); print('TraceQL allocations > 1000:',len(r['traces']))
