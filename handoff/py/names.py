import json,sys,os,glob,collections,re
S=sys.argv[1]
R=S+'/src/orca/resources/profiles/Prusa'
def load(t):
    o={}
    for f in glob.glob(R+'/'+t+'/**/*.json',recursive=True):
        d=json.load(open(f)); o[d['name']]=d
    return o
m=load('machine')
def res(M,n,k):
    while n in M:
        if k in M[n]: return M[n][k]
        n=M[n].get('inherits')
print("MACHINES")
for n,d in sorted(m.items()):
    if d['type']=='machine' and d.get('instantiation')=='true': print('  ',n,'|',res(m,n,'printer_model'),'|',res(m,n,'printer_variant'),'|',d.get('renamed_from',''))
p=load('process'); by=collections.defaultdict(list)
for n,d in p.items():
    if d.get('instantiation')=='true':
        by[n.split('@')[1] if '@' in n else '-'].append(n.split('@')[0].strip())
print("PROCESS SUFFIX")
for k,v in sorted(by.items()): print('  @'+k,len(v),';',', '.join(sorted(v))[:150])
f=load('filament'); by=collections.defaultdict(list); 
for n,d in f.items():
    if d.get('instantiation')=='true': by[n.split('@')[1] if '@' in n else '-'].append(n.split('@')[0].strip())
print("FILAMENT SUFFIX")
for k,v in sorted(by.items()): print('  @'+k,len(v),';',', '.join(sorted(v))[:400])
