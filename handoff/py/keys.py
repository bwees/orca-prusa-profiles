import re,json,sys
S=sys.argv[1]
def opts(p):
    t=open(p).read(); return dict(re.findall(r'add(?:_nullable)?\("([a-z_A-Z0-9]+)",\s*co(\w+)\)',t))
po=opts(S+'/src/ps298/PrintConfig.cpp'); oo=opts(S+'/src/orca/src/libslic3r/PrintConfig.cpp')
d=dict(l.rstrip('\n').split(' = ',1) for l in open(S+'/cli/defaults.ini') if ' = ' in l)
r=json.load(open(S+'/an/resolved.json'))
print(len(po),len(oo),len(d))
for t in ('printer','print','filament'):
    keys={}
    for n,p in r[t].items():
        if n.startswith('*'):continue
        for k,v in p.items(): keys.setdefault(k,{}).setdefault(v,0); keys[k][v]+=1
    print('=====',t,len(r[t]))
    for k in sorted(keys):
        if k.startswith(';') : continue
        vs=keys[k]; same='=' if k in oo else ' '
        ex=' | '.join(x[:22] for x in sorted(vs,key=lambda x:-vs[x])[:5])
        print(f"{same}{k}:{po.get(k)}>{oo.get(k)} n{len(vs)} def[{d.get(k,'-')[:20]}] {ex}")
