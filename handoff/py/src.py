import json,sys,re,collections
S=sys.argv[1]; r=json.load(open(S+'/an/resolved.json'))
old=re.compile(r'MK2|MK2\.5')
print("PRINTERS"); 
by=collections.OrderedDict()
for n,p in r['printer'].items():
    if n.startswith('*') or old.search(p.get('printer_model','')) : continue
    by.setdefault(p.get('printer_model'),[]).append(n+' ['+p.get('printer_variant','')+']'+(' {'+p['renamed_from']+'}' if 'renamed_from' in p else ''))
for k,v in by.items(): print(k); [print('    ',x) for x in v]
for t in ('print','filament'):
    c=collections.defaultdict(list)
    for n,p in r[t].items():
        if n.startswith('*'): continue
        if t=='filament' and p.get('filament_vendor') not in ('Prusa Polymers','Generic','Made for Prusa'): continue
        a=n.split('@'); c[a[1] if len(a)>1 else '-'].append(a[0].strip())
    print(t)
    for k,v in sorted(c.items()): print('  @'+k,len(v),';',', '.join(sorted(set(v)))[:300])
