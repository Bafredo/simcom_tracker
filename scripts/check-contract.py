#!/usr/bin/env python3
"""Reject undocumented/removed routes and broken internal schema references."""
import json
import re
from pathlib import Path
root = Path(__file__).resolve().parent.parent
spec = json.loads((root / 'docs/openapi.json').read_text())
source = (root / 'backend/cmd/server/main.go').read_text()
actual = set(re.findall(r'mux.Handle(?:Func)?\("(GET|POST|PUT|DELETE) ([^" ]+)"', source))
documented = {(method.upper(), path) for path, methods in spec['paths'].items() for method in methods}
assert actual == documented, f'Contract drift: undocumented={actual-documented}, stale={documented-actual}'
def validate(value):
    if isinstance(value, dict):
        if '$ref' in value:
            target = spec
            for component in value['$ref'].removeprefix('#/').split('/'):
                target = target[component]
        for child in value.values(): validate(child)
    elif isinstance(value, list):
        for child in value: validate(child)
validate(spec)
print(f'Contract route inventory: {len(actual)} operations; schema references valid')
