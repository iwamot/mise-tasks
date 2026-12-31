"""Check how the pure functions, those in *_logic.py, are tested: by tables.

Each has a table of inputs and expected results, in the unit tests, which are
the files with `_logic` in their name. A test only calls the function and
compares. End-to-end tests have `e2e` in the names of their files, and there
are no others. It looks at the files that git tracks below the current
directory.
"""

import subprocess
import sys
from pathlib import Path

from tables_logic import findings

listed = subprocess.run(
    ["git", "ls-files", "-z", "--", "*.py"], stdout=subprocess.PIPE, check=True
)
paths = [Path(name) for name in listed.stdout.decode().split("\0") if name]
texts = {
    path.as_posix(): path.read_text(encoding="utf-8")
    for path in paths
    if path.is_file()
}
found = findings(texts)
for each in found:
    print(each, file=sys.stderr)
sys.exit(1 if found else 0)
