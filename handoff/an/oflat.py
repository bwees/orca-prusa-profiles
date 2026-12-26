import json,sys,os,glob
def load(root,kind):
    P={}
    for f in glob.glob(f'{root}/{kind}/**/*.json',recursive=True):
        d=json.load(open(f)); P[d['name']]=d
    return P
def flat(P,n):
    d=P[n]; b={}
    if d.get('inherits') and d['inherits'] in P: b=flat(P,d['inherits'])
    for i in d.get('include',[]) or []:
        if i in P: b.update(flat(P,i))
    b.update({k:v for k,v in d.items() if k not in('inherits','include')})
    return b
