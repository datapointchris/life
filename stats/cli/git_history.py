"""Read a window of git history once, for the views that count it several ways."""

from __future__ import annotations

import dataclasses as dc
import datetime as dt
import re
import subprocess  # nosec B404 — only used for git commands with list args

# Opens each commit's header line, which no numstat or summary line starts with.
COMMIT_MARK = '\x01'
# How git names a renamed file: `docs/{old => new}/page.md`, or `old => new` where the paths share no directory.
RENAME_IN_BRACES = re.compile(r'\{(?:.*) => (.*)\}')


@dc.dataclass(frozen=True)
class FileChange:
    """One file in one commit. git counts no lines in a binary file, so both counts are None there."""

    path: str
    added: int | None
    deleted: int | None


@dc.dataclass(frozen=True)
class Commit:
    committed_at: dt.datetime
    # In the author's own time zone.
    author_hour: int
    changes: list[FileChange] = dc.field(default_factory=list)
    created: list[str] = dc.field(default_factory=list)
    removed: list[str] = dc.field(default_factory=list)


def path_after_rename(path: str) -> str:
    """The new path of a file that git shows as renamed, or the path as given."""
    if ' => ' not in path:
        return path
    if RENAME_IN_BRACES.search(path):
        # An empty side of the braces leaves two slashes together.
        return RENAME_IN_BRACES.sub(lambda renamed: renamed[1], path).replace('//', '/')
    return path.partition(' => ')[2]


def line_count(count: str) -> int | None:
    return None if count == '-' else int(count)


def commits_since(since: str | None) -> list[Commit]:
    """Every commit reachable from HEAD and committed after `since`, newest first. None reads the whole history.

    A merge is a commit with no changes, as `git log` shows it.
    """
    window = [f'--since={since}'] if since else []
    log = subprocess.run(  # nosec B603 B607 — fixed git binary, no shell
        ['git', 'log', *window, '--numstat', '--summary', '--date=format:%H', f'--format={COMMIT_MARK}%cI %ad'],
        capture_output=True,
        text=True,
    )
    commits: list[Commit] = []
    for line in log.stdout.split('\n'):
        if line.startswith(COMMIT_MARK):
            committed_at, author_hour = line.removeprefix(COMMIT_MARK).split()
            commits.append(Commit(dt.datetime.fromisoformat(committed_at), int(author_hour)))
        elif line.startswith(' create mode '):
            commits[-1].created.append(line.split(' ', 4)[4])
        elif line.startswith(' delete mode '):
            commits[-1].removed.append(line.split(' ', 4)[4])
        elif line and not line.startswith(' '):
            added, deleted, path = line.split('\t', 2)
            commits[-1].changes.append(FileChange(path_after_rename(path), line_count(added), line_count(deleted)))
    return commits
