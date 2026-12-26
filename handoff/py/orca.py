import re,json,sys
S=sys.argv[1]
t=open(S+'/src/orca/src/libslic3r/PrintConfig.cpp').read()
parts=re.split(r'(?=\bdef\s*=\s*this->add(?:_nullable)?\()',t)
o={}
for b in parts[1:]:
    m=re.match(r'def\s*=\s*this->add(_nullable)?\("(\w+)",\s*co(\w+)\)',b)
    if not m: continue
    e=re.findall(r'enum_values\.(?:push_back|emplace_back)\("([^"]*)"\)',b)
    dv=re.search(r'set_default_value\((.*?)\);',b,re.S)
    o[m[2]]={'type':m[3],'nullable':bool(m[1]),'enum':e,'default':re.sub(r'\s+',' ',dv[1])[:160] if dv else None,'ratio':(re.search(r'ratio_over\s*=\s*"(\w+)"',b) or [0,None])[1],'tip':''.join(re.findall(r'"((?:[^"\\]|\\.)*)"',re.search(r'tooltip\s*=(.*?);\n',b,re.S)[1])) if re.search(r'tooltip\s*=(.*?);\n',b,re.S) else ''}
json.dump(o,open(S+'/an/orca_opts.json','w'),indent=1)
print(len(o))
