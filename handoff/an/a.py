import re,sys,json,collections,glob,os
S=sys.argv[1]
secs={};cur=None
for l in open(S+'/src/settings-fff/PrusaResearch/2.5.20.ini',encoding='utf8'):
    l=l.rstrip('\n')
    if l.startswith('['): 
        t,_,n=l[1:-1].partition(':');cur=secs.setdefault((t,n),{});continue
    if not l.strip() or l.startswith('#') or cur is None: continue
    k,_,v=l.partition('=');cur[k.strip()]=v.strip()
memo={}
def res(t,n):
    if (t,n) in memo: return memo[t,n]
    d={};s=secs[(t,n)]
    for p in [x.strip() for x in s.get('inherits','').split(';') if x.strip()]:
        d.update(res(t,p))
    d.update({k:v for k,v in s.items() if k!='inherits'})
    memo[t,n]=d;return d
R={t:{n:res(t,n) for (tt,n) in secs if tt==t and '*' not in n} for t in('printer','print','filament')}
pc=open(S+'/src/orca/src/libslic3r/PrintConfig.cpp').read()
orca=set(re.findall(r'this->add(?:_nullable)?\("([a-z0-9_A-Z]+)"',pc))
print('orca keys',len(orca))
leg=pc[pc.index('::handle_legacy('):]
for t in R:
    c=collections.defaultdict(collections.Counter)
    for d in R[t].values():
        for k,v in d.items(): c[k][v]+=1
    same=[k for k in c if k in orca]; no=[k for k in c if k not in orca]
    print('\n##',t,'presets',len(R[t]),'keys',len(c),'same-name',len(same),'missing',len(no))
    for k in sorted(no): print('  ',k,'LEG' if '"%s"'%k in leg else '',len(c[k]),[x[:30] for x,_ in c[k].most_common(3)])
gc=[];v=collections.Counter()
for t in R:
    for d in R[t].values():
        for k,x in d.items():
            if 'gcode' in k: gc.append(x)
u=set(gc);print('\nunique gcodes',len(u))
for x in u:
    for m in re.findall(r'[\[{]([^\]}]*)[\]}]',x):
        m=re.sub(r'"(\\.|[^"])*"|/[^/]*/','',m)
        for w in set(re.findall(r'[a-z_][a-z_0-9]{3,}',m)): v[w]+=1
print({w:n for w,n in v.items() if w not in orca})
print('conds print',len({d.get('compatible_printers_condition') for d in R['print'].values()}),'fil',len({d.get('compatible_printers_condition') for d in R['filament'].values()}),'fil->print',{d.get('compatible_prints_condition') for d in R['filament'].values()})
ven=collections.Counter(d.get('filament_vendor') for d in R['filament'].values());print(len(ven),ven.most_common(25))
print(collections.Counter(d.get('printer_model') for d in R['printer'].values()))
json.dump(R,open(S+'/an/resolved.json','w'))
