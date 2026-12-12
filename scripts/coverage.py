"""Merge cross-package Go profiles, counting each production statement once."""
from pathlib import Path
import os

blocks = {}
with Path("bin/all.cover").open() as profile:
    if next(profile).strip() != "mode: set":
        raise ValueError("Expected Go set coverage")
    for line in profile:
        span, size, hit = line.split()
        if any(part in span for part in ("/acceptancetests/", "/testhelper/", "/website-scaffold/")):
            continue
        blocks[span] = int(size), max(int(hit), blocks.get(span, (0, 0))[1])

with Path("bin/provider.cover").open("w") as profile:
    print("mode: set", file=profile)
    for span, (size, hit) in sorted(blocks.items()):
        print(span, size, hit, file=profile)


def coverage(label, fragment):
    rows = [v for k, v in blocks.items() if fragment in k]
    count = sum(size for size, _ in rows)
    hit = sum(size for size, seen in rows if seen)
    return f"| {label} | {hit:,} / {count:,} | {hit / count:.2%} |"


report = "\n".join([
    "## Go unit test coverage",
    "| Area | Statements | Covered |",
    "| --- | ---: | ---: |",
    coverage("Provider", ""),
    coverage("Workload identity", "/resource_serviceendpoint_workload_identity.go:"),
    coverage("Connection sharing", "/resource_serviceendpoint_project_permissions.go:"),
    coverage("Write-only helpers", "/internal/utils/writeonly/"),
])
print(report)
if os.getenv("GITHUB_STEP_SUMMARY"):
    with open(os.environ["GITHUB_STEP_SUMMARY"], "a") as summary:
        print(report, file=summary)
