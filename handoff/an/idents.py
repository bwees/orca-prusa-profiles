import json,re,sys,collections
S=sys.argv[1];R=json.load(open(S+'/an/resolved.json'))
KW=set('if elsif else endif local global and or not true false min max int round digits zdigits random size empty is_nil one_of interpolate_table regex ceil floor abs is_vector repeat mod'.split())
use=collections.defaultdict(set)
for t in R:
  for n,d in R[t].items():
    for k,x in d.items():
      if ('gcode' not in k or k.startswith(';')) and k!='output_filename_format': continue
      if k in('gcode_flavor','gcode_label_objects','gcode_resolution','gcode_comments','binary_gcode','gcode_substitutions'): continue
      for blk in re.findall(r'\{((?:[^{}"/]|"(?:\\.|[^"\\])*"|/(?:[^/\\{}]|\\.)*/|/)*)\}|\[([a-z_0-9A-Z]+)\]',x):
        b=blk[0] or blk[1]
        b=re.sub(r'"(\\.|[^"\\])*"','""',b); b=re.sub(r'(=~|!~)\s*/[^/]*/','',b)
        for w in re.findall(r'(?<![\w.])[a-zA-Z_]\w*',b):
          if w not in KW: use[w].add((t,k))
opts=set(re.findall(r'add(?:_nullable)?\("(\w+)"',open(S+'/src/orca/src/libslic3r/PrintConfig.cpp').read()))
import glob
gc=''.join(open(f,errors='replace').read() for f in [S+'/src/orca/src/libslic3r/'+x for x in('GCode.cpp','Print.cpp','PlaceholderParser.cpp','PrintBase.cpp')])
for w in sorted(use):
  if w in opts: continue
  print(w, 'RUNTIME' if '"%s"'%w in gc else 'NONE', sorted(use[w])[:4])
