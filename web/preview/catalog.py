from pathlib import Path
import json
import yaml

employees, skills = [], []
for path in sorted(Path('../../skills').glob('*/SKILL.md')):
    text = path.read_text()
    meta = yaml.safe_load(text.split('---')[1])
    skills.append(dict(id=path.parent.name, name=meta['name'], version=meta['version'],
                       desc=meta['description'], body=text.split('---',2)[2]))
for path in sorted(Path('../../employees').glob('*.yaml')):
    config = yaml.safe_load(path.read_text())
    m, s = config['metadata'], config['spec']
    employees.append(dict(**m, id=m['badge'], duty=s['duty'], icon=s.get('icon','spark'),
                          guardrails=s['guardrails'], activeRevisionVer='v1.0',
                          skills=[dict(name=n,ver=next((k['version'] for k in skills if k['name']==n),''))
                                  for n in s['skills']],
                          toolsAllowlist=[dict(name=t['name'],hitl=t['mode']=='hitl_required')
                                          for t in s['toolsAllowlist']]))
print(json.dumps(dict(employees=employees,skills=skills)))
