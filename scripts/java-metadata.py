"""Fills in the Maven metadata that Maven Central requires.

The generator writes these fields only for packages that Pulumi publishes and
leaves them empty for everyone else. Runs after "make generate_java".
"""

import sys

FIELDS = [
    ('inceptionYear = ""', 'inceptionYear = "2026"'),
    ('name = ""\n                packaging', 'name = "pulumi-motherduck"\n                packaging'),
    ('id = ""\n', 'id = "motherduck"\n'),
    ('name = ""\n                        email = ""', 'name = "MotherDuck"\n                        email = "support@motherduck.com"'),
]

path = sys.argv[1]
with open(path, encoding="utf-8") as file:
    text = file.read()
for old, new in FIELDS:
    if text.count(old) != 1:
        sys.exit(f"{path} no longer contains {old!r} once, update {sys.argv[0]}")
    text = text.replace(old, new)
with open(path, "w", encoding="utf-8") as file:
    file.write(text)
