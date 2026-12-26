import re,json,sys
S=sys.argv[1]
exec(open(S+'/py/keys.py').read().split("print(len(po)")[0])
r=json.load(open(S+'/an/resolved.json'))
used=set(k for t in r.values() for p in t.values() for k in p)
print("PRUSA options never set in presets:")
for k,v in d.items():
    if k not in used: print(('=' if k in oo else ' ')+k+':'+po.get(k,'?')+' = '+v[:40])
P=open(S+'/src/orca/src/libslic3r/Preset.cpp').read()
for name in re.findall(r's_Preset_(\w+)\s*(?:=|\{)',P):
    m=re.search(r's_Preset_'+name+r'\s*=?\s*\{(.*?)\};',P,re.S)
    if m: print('ORCA',name,' '.join(re.findall(r'"([a-zA-Z_0-9]+)"',re.sub(r'//.*','',m.group(1)))))
