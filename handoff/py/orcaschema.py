import re,json,sys
S,out=sys.argv[1:3]
o=json.load(open(S+'/an/orca_opts.json'))
t=open(S+'/src/orca/src/libslic3r/Preset.cpp').read()
t=re.sub(r'/\*.*?\*/|//[^\n]*','',t,flags=re.S)
def lst(n):
    m=re.search(n+r'\s*\{(.*?)\};',t,re.S); return re.findall(r'"([^"]+)"',m.group(1))
scope={}
for k in lst('s_Preset_print_options'): scope[k]='process'
for k in lst('s_Preset_filament_options'): scope[k]='filament'
for n in ('s_Preset_machine_limits_options','s_Preset_printer_options'):
    for k in lst(n): scope.setdefault(k,'machine')
both=[k for k in lst('s_Preset_printer_options') if scope[k]!='machine']
pc=open(S+'/src/orca/src/libslic3r/PrintConfig.cpp').read()
m=re.search(r'void PrintConfigDef::init_extruder_option_keys\(\).*?\n}',pc,re.S)
ext=re.findall(r'"([^"]+)"',m.group(0).split('m_extruder_retract_keys')[0])
print('extruder',ext, 'both',both)
for k in ext: scope.setdefault(k,'machine')
res={}
for k,s in scope.items():
    d=o.get(k)
    if d is None and k.startswith('filament_') and k[9:] in o: d=dict(o[k[9:]],nullable=True)
    if d is None and k.startswith('machine_max_'): d={'type':'Floats','enum':[]}
    if d is None: print('no def',k,s); continue
    res[k]={'type':d['type'],'scope':s}
    if d.get('nullable'): res[k]['nullable']=True
    if d['enum']: res[k]['values']=d['enum']
print(len(res))
print({k:v.get('values') for k,v in res.items() if v['type'].startswith('Enum') and not v.get('values')})
json.dump(res,open(out,'w'),indent=1,sort_keys=True)
