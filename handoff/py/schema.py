import re,json,sys
S,out=sys.argv[1:3]
def opts(p):
    t=open(p).read(); return dict(re.findall(r'add(?:_nullable)?\("([a-z_A-Z0-9]+)",\s*co(\w+)\)',t))
po=opts(S+'/src/ps298/PrintConfig.cpp')
d=dict(l.rstrip('\n').split(' = ',1) if ' = ' in l else (l.rstrip('\n').split(' =')[0],'') for l in open(S+'/cli/defaults.ini') if ' =' in l and not l.startswith('#'))
res={}
for k,v in d.items():
    t=po.get(k)
    if t is None:
        if k.startswith('machine_max_'): t='Floats'
        elif k.startswith('filament_') and k[9:] in po: t=po[k[9:]]
        elif k in('filament_retract_length','filament_retract_speed'): t='Floats'
    res[k]={'type':t,'default':v}
for k,t in po.items():
    if k not in res: res[k]={'type':t}
print([k for k in res if res[k]['type'] is None])
json.dump(res,open(out,'w'),indent=1,sort_keys=True)
