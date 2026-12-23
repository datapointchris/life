"""Render code churn analysis with Rich tables.

Every table is counted from one read of git history.

Usage from bash dispatch:
    python -m stats.cli.churn_view [days|all]
"""

from __future__ import annotations

import sys
from collections import Counter
from collections.abc import Iterable
from pathlib import Path

from rich.console import Console

from stats.cli.git_history import Commit
from stats.cli.git_history import commits_since


def most_modified_files(commits: list[Commit], limit: int) -> list[tuple[int, str]]:
    """Count how many commits touched each file."""
    counts = Counter(change.path for commit in commits for change in commit.changes if not change.path.endswith('.lock'))
    return [(count, path) for path, count in counts.most_common(limit)]


def most_lines_changed(commits: list[Commit], limit: int) -> list[tuple[int, int, int, str]]:
    """Aggregate added/deleted lines per file, leaving out binary files."""
    adds: Counter[str] = Counter()
    dels: Counter[str] = Counter()
    for commit in commits:
        for change in commit.changes:
            if change.added is None or change.deleted is None or change.path.endswith('.lock'):
                continue
            adds[change.path] += change.added
            dels[change.path] += change.deleted

    files = [(adds[path] + dels[path], adds[path], dels[path], path) for path in adds]
    return sorted(files, key=lambda file: -file[0])[:limit]


def distinct_files(paths: Iterable[str]) -> list[str]:
    """Each path once, in the order given, without lock files."""
    return [path for path in dict.fromkeys(paths) if not path.endswith('.lock')]


def created_files(commits: list[Commit], limit: int) -> list[str]:
    """Files these commits added that still exist."""
    created = distinct_files(path for commit in commits for path in commit.created)
    return [path for path in created if Path(path).exists()][-limit:]


def removed_files(commits: list[Commit], limit: int) -> list[str]:
    """Files these commits deleted."""
    return distinct_files(path for commit in commits for path in commit.removed)[-limit:]


def churn_by_directory(commits: list[Commit], limit: int) -> list[tuple[int, str]]:
    """Aggregate file changes by top-level directory pair."""
    counts: Counter[str] = Counter()
    for commit in commits:
        for change in commit.changes:
            parts = change.path.split('/')
            if len(parts) >= 3:
                counts[f'{parts[0]}/{parts[1]}'] += 1

    return [(count, directory) for directory, count in counts.most_common(limit)]


def render(days: int | None = 30, *, console: Console | None = None) -> None:
    """Render code churn analysis.

    Args:
        days: Number of days to analyze. None means all time.
        console: Rich Console (created if not provided).
    """
    con = console or Console()
    commits = commits_since(f'{days} days ago' if days else None)
    limit = 10 if days else 15

    con.print()
    if days:
        con.print(f'[bold green]Code Churn Analysis (last {days} days)[/bold green]')
    else:
        first_date = commits[-1].committed_at.date() if commits else '?'
        con.print(f'[bold green]Code Churn Analysis (all time - {len(commits)} commits since {first_date})[/bold green]')
    con.print()

    # Most Modified Files
    modified = most_modified_files(commits, limit)
    if modified:
        con.print('[bold blue]Most Modified Files[/bold blue]')
        for count, f in modified:
            con.print(f'  {count:5d} changes  {f}')
        con.print()

    # Most Lines Changed
    lines_data = most_lines_changed(commits, limit)
    if lines_data:
        con.print('[bold blue]Most Lines Changed[/bold blue]')
        for line_total, line_added, line_deleted, line_file in lines_data:
            con.print(f'  {line_total:6d} lines  [green]+{line_added:<6d}[/green] [red]-{line_deleted:<6d}[/red]  {line_file}')
        con.print()

    # Created / Deleted (only for time-windowed mode)
    if days:
        created = created_files(commits, limit)
        if created:
            con.print('[bold blue]Recently Created Files[/bold blue]')
            for f in created:
                con.print(f'  [green]+[/green] {f}')
            con.print()

        removed = removed_files(commits, limit)
        if removed:
            con.print('[bold blue]Recently Deleted Files[/bold blue]')
            for f in removed:
                con.print(f'  [red]-[/red] {f}')
            con.print()

    # Churn by Directory
    dir_churn = churn_by_directory(commits, limit)
    if dir_churn:
        con.print('[bold blue]Churn by Directory[/bold blue]')
        for count, d in dir_churn:
            con.print(f'  {count:5d} changes  {d}/')


if __name__ == '__main__':
    if len(sys.argv) > 1 and sys.argv[1] == 'all':
        render(days=None)
    elif len(sys.argv) > 1:
        render(days=int(sys.argv[1]))
    else:
        render(days=30)
