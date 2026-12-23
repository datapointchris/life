"""Render project trend metrics with Rich tables and charts.

Covers commit velocity, code churn, test suite snapshot, Python LOC,
daily commits heatmap, and commit time-of-day histogram. Every figure
from git is counted from one read of the last 30 days.

Usage from bash dispatch:
    python -m stats.cli.trends_view "$STATS_DATA_DIR"
"""

from __future__ import annotations

import datetime as dt
import sys
from collections import Counter

from rich.console import Console

from stats.cli.charts import vertical_bars
from stats.cli.data import load_snapshot
from stats.cli.git_history import Commit
from stats.cli.git_history import commits_since
from stats.config import load_config


def lines_changed(commits: list[Commit], suffix: str = '') -> tuple[int, int]:
    """Total (added, deleted) lines over the files whose path ends in `suffix`."""
    changes = [change for commit in commits for change in commit.changes if change.path.endswith(suffix)]
    return sum(change.added or 0 for change in changes), sum(change.deleted or 0 for change in changes)


def delta_str(current: int, previous: int) -> str:
    """Format a percentage change with colored arrow."""
    if previous == 0:
        return ''
    change = (current - previous) * 100 // previous
    if change > 0:
        return f" ([green]\u2191{change}%[/green] vs prev week's {previous})"
    if change < 0:
        return f" ([red]\u2193{abs(change)}%[/red] vs prev week's {previous})"
    return ' (same as prev week)'


def net_str(net: int) -> str:
    """Format a net line change with color."""
    if net >= 0:
        return f'[green]+{net:,}[/green]'
    return f'[red]{net:,}[/red]'


def render_commit_velocity(con: Console, month_commits: list[Commit], now: dt.datetime) -> None:
    """Commit counts for today, 7d, 30d with delta vs previous period."""
    ages = [now - commit.committed_at for commit in month_commits]
    today = sum(commit.committed_at.astimezone().date() == now.date() for commit in month_commits)
    week = sum(age <= dt.timedelta(days=7) for age in ages)
    month = len(month_commits)
    prev_week = sum(dt.timedelta(days=7) < age <= dt.timedelta(days=14) for age in ages)

    con.print('[bold blue]Commit Velocity[/bold blue]')
    con.print(f'  {"Today:":<14} {today} commits')
    delta = delta_str(week, prev_week) if prev_week > 0 else ''
    con.print(f'  {"Last 7 days:":<14} {week} commits{delta}')
    con.print(f'  {"Last 30 days:":<14} {month} commits')
    con.print()


def render_code_churn(con: Console, week_commits: list[Commit], month_commits: list[Commit]) -> None:
    """Lines added/deleted for 7d and 30d."""
    w_add, w_del = lines_changed(week_commits)
    m_add, m_del = lines_changed(month_commits)

    con.print('[bold blue]Code Churn (lines changed)[/bold blue]')
    con.print(f'  {"Last 7 days:":<14} [green]+{w_add:,}[/green] / [red]-{w_del:,}[/red]')
    con.print(f'  {"Last 30 days:":<14} [green]+{m_add:,}[/green] / [red]-{m_del:,}[/red]')
    con.print()


def safe_int(value: int | float | str | None, default: int = 0) -> int:
    if value is None:
        return default
    try:
        return int(value)
    except ValueError, TypeError:
        return default


def safe_float(value: int | float | str | None, default: float = 0.0) -> float:
    if value is None:
        return default
    try:
        return float(value)
    except ValueError, TypeError:
        return default


def render_test_suite(con: Console, snap: dict | None) -> None:
    """Test suite summary from snapshot."""
    con.print('[bold blue]Test Suite (from latest snapshot)[/bold blue]')
    if not snap:
        con.print('  [dim]No stats snapshots found[/dim]')
        con.print()
        return

    tests = snap.get('tests', {})
    fe = snap.get('frontend_tests', {})
    e2e = snap.get('e2e_tests', {})

    py_t = safe_int(tests.get('active', tests.get('total')))
    fe_t = safe_int(fe.get('active', fe.get('total')))
    e2e_t = safe_int(e2e.get('total'))
    all_t = py_t + fe_t + e2e_t

    all_failed = sum(safe_int(s.get('failed')) for s in (tests, fe, e2e))
    all_skipped = sum(safe_int(s.get('skipped')) for s in (tests, fe, e2e))
    all_dur = sum(safe_float(s.get('duration_seconds')) for s in (tests, fe, e2e))
    cov = safe_float(snap.get('coverage', {}).get('line_percent'))

    status = f'([red]{all_failed} failed[/red])' if all_failed > 0 else '([green]all passing[/green])'
    con.print(f'  {"Active:":<14} {all_t} tests {status}')
    con.print(f'    Python:    {py_t}')
    con.print(f'    Frontend:  {fe_t}')
    if e2e_t > 0:
        con.print(f'    E2E:       {e2e_t}')
    if all_skipped > 0:
        con.print(f'  {"Skipped:":<14} [yellow]{all_skipped}[/yellow]')
    if cov > 0:
        con.print(f'  {"Coverage:":<14} {cov:.1f}%')
    else:
        con.print(f'  {"Coverage:":<14} [dim]not collected[/dim]')
    con.print(f'  {"Duration:":<14} {all_dur:.0f}s')
    con.print()


def render_python_loc(con: Console, week_commits: list[Commit], month_commits: list[Commit]) -> None:
    """Python-specific line changes for 7d and 30d."""
    w_add, w_del = lines_changed(week_commits, '.py')
    m_add, m_del = lines_changed(month_commits, '.py')
    w_net = w_add - w_del
    m_net = m_add - m_del

    con.print('[bold blue]Python LOC (from git)[/bold blue]')
    con.print(f'  {"Last 7 days:":<14} {net_str(w_net)} net ([green]+{w_add:,}[/green]/[red]-{w_del:,}[/red])')
    con.print(f'  {"Last 30 days:":<14} {net_str(m_net)} net ([green]+{m_add:,}[/green]/[red]-{m_del:,}[/red])')
    con.print()


def render_hot_files(con: Console, week_commits: list[Commit]) -> None:
    """Most frequently modified files in the last 7 days."""
    counts = Counter(change.path for commit in week_commits for change in commit.changes)
    if not counts:
        return

    con.print('[bold blue]Hot Files (7 days)[/bold blue]')
    for file, count in counts.most_common(5):
        if count > 1:
            con.print(f'  {count:2d}x  {file}')
    con.print()


def render_daily_commits(con: Console, month_commits: list[Commit], now: dt.datetime) -> None:
    """30-day daily commit chart using vertical bars."""
    by_day = Counter(commit.committed_at.astimezone().date() for commit in month_commits)
    days = [now.date() - dt.timedelta(days=i) for i in range(29, -1, -1)]
    labels = [day.strftime('%a')[0] for day in days]
    values = [float(by_day[day]) for day in days]

    vertical_bars('Daily Commits (30 days)', labels, values, color='green', height=10, console=con)
    con.print()


def render_hourly_histogram(con: Console, month_commits: list[Commit]) -> None:
    """Commit time-of-day distribution as vertical bars."""
    if not month_commits:
        return

    by_hour = Counter(commit.author_hour for commit in month_commits)
    labels = [str(h) for h in range(24)]
    values = [float(by_hour[h]) for h in range(24)]

    vertical_bars('Commit Time of Day (30 days)', labels, values, color='cyan', height=10, console=con)


def render(data_dir: str, *, console: Console | None = None) -> None:
    """Render the full trends view.

    Args:
        data_dir: Directory containing snapshot files.
        console: Rich Console (created if not provided).
    """
    con = console or Console()
    snap = load_snapshot(data_dir)
    now = dt.datetime.now(dt.UTC).astimezone()
    month_commits = commits_since('30 days ago')
    week_commits = [commit for commit in month_commits if now - commit.committed_at <= dt.timedelta(days=7)]

    con.print()
    con.print('[bold green]Project Trends[/bold green]')
    con.print()

    render_commit_velocity(con, month_commits, now)
    render_code_churn(con, week_commits, month_commits)
    render_test_suite(con, snap)
    render_python_loc(con, week_commits, month_commits)
    render_hot_files(con, week_commits)
    render_daily_commits(con, month_commits, now)
    render_hourly_histogram(con, month_commits)


if __name__ == '__main__':
    stats_data_dir = sys.argv[1] if len(sys.argv) > 1 else load_config()['data_dir']
    render(stats_data_dir)
