import json,sys,glob,os
def load(root):
    m={}
    for sub in ('machine','process','filament'):
        for base in (root,os.path.join(os.path.dirname(root),'OrcaFilamentLibrary')):
            for f in glob.glob(os.path.join(base,sub,'**','*.json'),recursive=True):
                d=json.load(open(f)); m.setdefault((sub,d['name']),d)
    return m
def flat(m,t,n):
    d=m[(t,n)];o={}
    if d.get('inherits'): o=flat(m,t,d['inherits'])
    for i in d.get('include',[]) or []: o.update({k:v for k,v in flat(m,t,i).items() if k not in('name','inherits','type','include')})
    o={k:v for k,v in o.items()}; o.update(d); return o
if __name__=='__main__':
    m=load(sys.argv[1]); print(json.dumps(flat(m,sys.argv[2],sys.argv[3]),indent=1,ensure_ascii=False))
