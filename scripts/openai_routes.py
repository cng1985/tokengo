"""Generate the reviewed operations list from openai/openai-openapi openapi.yaml."""

import re
import sys
from pathlib import Path

source = Path(sys.argv[1]).read_text()
paths = source.split("\npaths:\n", 1)[1].split("\nwebhooks:", 1)[0]
routes = set()
for line in paths.splitlines():
    if match := re.fullmatch(r"  (/.*):", line):
        path = match[1].split("?")[0]
    elif match := re.fullmatch(r"    (get|post|delete|patch|put):", line):
        routes.add(f"{match[1].upper()} {path}")
assert len(routes) > 300
Path("internal/platform/ai/routes.txt").write_text(
    "".join(r + "\n" for r in sorted(routes))
)
