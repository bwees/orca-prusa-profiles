import json,sys
S=sys.argv[1];o=json.load(open(S+'/an/orca_opts.json'))
for k in sys.argv[2:]:
    x=o.get(k)
    if not x: print(k,'---NONE');continue
    print(f"{k}:{x['type']}{'?' if x['nullable'] else ''} ={x['default']} ratio={x['ratio']} {x['enum'] or ''}\n     {x['tip'][:330]}")
