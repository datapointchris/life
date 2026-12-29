"""Radon collector runner - captures code complexity metrics."""

from __future__ import annotations

import datetime as dt
import hashlib
import json
import os
import subprocess  # nosec B404
import time
from contextlib import suppress
from importlib.metadata import version
from pathlib import Path

from stats.collectors.walk import iter_files
from stats.config import load_config
from stats.schemas.collectors.radon import FileComplexity
from stats.schemas.collectors.radon import FunctionComplexity
from stats.schemas.collectors.radon import RadonCollectEvent

RADON_FLAGS = ('-j',)
CACHE_FILE = 'radon-cache.json'


def start_radon(subcommand: str, python_files: list[str]) -> subprocess.Popen[str]:
    return subprocess.Popen(  # nosec B603 B607
        ['uv', 'run', 'radon', subcommand, *RADON_FLAGS, *python_files],
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
    )


def cache_key(content: bytes, radon_version: str) -> str:
    """Key a file's radon result by everything radon's answer depends on.

    Radon reads the working-tree file, so the key is the file's bytes rather
    than its path or its committed blob. The radon version and its flags are in
    the key too, because either can change the answer for the same bytes.
    """
    digest = hashlib.sha256()
    digest.update(f'{radon_version}\0{" ".join(RADON_FLAGS)}\0'.encode())
    digest.update(content)
    return digest.hexdigest()


def read_cache(path: Path) -> dict[str, dict]:
    with suppress(OSError, json.JSONDecodeError):
        cached = json.loads(path.read_text())
        if isinstance(cached, dict):
            return cached
    return {}


def write_cache(path: Path, entries: dict[str, dict]) -> None:
    """Replace the cache in one rename, so a killed collect leaves the previous cache whole."""
    path.parent.mkdir(parents=True, exist_ok=True)
    partial = path.with_name(f'{path.name}.{os.getpid()}.tmp')
    partial.write_text(json.dumps(entries))
    partial.replace(path)


def read_json(process: subprocess.Popen[str]) -> dict:
    stdout, _ = process.communicate()
    if process.returncode != 0 or not stdout:
        return {}
    with suppress(json.JSONDecodeError):
        return json.loads(stdout)
    return {}


def run(branch: str, project: str, root_path: str = '.', cache_path: Path | None = None) -> RadonCollectEvent | None:
    """Collect code complexity metrics using radon.

    Radon runs only on the files whose key the cache does not hold, so a commit
    pays for the files it changed rather than for the whole tree.

    Args:
        branch: Current git branch
        project: Project name
        root_path: Root path to analyze (default: current directory)
        cache_path: File holding each file's radon result by its key (default:
            radon-cache.json in the devstats data dir)

    Returns:
        RadonCollectEvent with complexity metrics, or None if radon fails
    """
    start_time = time.perf_counter()

    # Migrations are generated, so their complexity says nothing about the code
    # anyone writes.
    python_files = [str(f) for f in iter_files(root_path, '.py') if 'alembic' not in str(f)]

    if not python_files:
        return None

    if cache_path is None:
        cache_path = Path(load_config()['data_dir']) / CACHE_FILE
    radon_version = version('radon')
    keys = {filepath: cache_key(Path(filepath).read_bytes(), radon_version) for filepath in python_files}
    cached = read_cache(cache_path)
    misses = [filepath for filepath in python_files if keys[filepath] not in cached]

    if misses:
        # Both passes parse the same files and neither needs the other's output,
        # so they run concurrently — radon's own parse is the whole cost here.
        cc_process = start_radon('cc', misses)
        mi_process = start_radon('mi', misses)
        cc_fresh = read_json(cc_process)
        mi_fresh = read_json(mi_process)
        # Radon's JSON leaves out a file it found nothing in, so after both
        # passes answered, a missing file's result is the empty one. A pass
        # that failed answered nothing, and its files are read again next time.
        if cc_fresh and mi_fresh:
            for filepath in misses:
                cached[keys[filepath]] = {'cc': cc_fresh.get(filepath, []), 'mi': mi_fresh.get(filepath, {})}

    current_keys = set(keys.values())
    kept = {key: entry for key, entry in cached.items() if key in current_keys}
    if misses or len(kept) != len(cached):
        write_cache(cache_path, kept)

    cc_data = {filepath: kept[keys[filepath]]['cc'] for filepath in python_files if keys[filepath] in kept}
    mi_data = {filepath: kept[keys[filepath]]['mi'] for filepath in python_files if keys[filepath] in kept}

    # Combine into file complexity records
    files: list[FileComplexity] = []
    total_complexity = 0
    total_mi = 0.0

    for filepath in python_files:
        cc_funcs = cc_data.get(filepath, [])
        mi_info = mi_data.get(filepath, {})

        if not cc_funcs and not mi_info:
            continue

        functions = [
            FunctionComplexity(
                name=f.get('name', ''),
                complexity=f.get('complexity', 0),
                rank=f.get('rank', 'A'),
                lineno=f.get('lineno', 0),
            )
            for f in cc_funcs[:10]  # Top 10 functions per file
        ]

        complexities = [f.get('complexity', 0) for f in cc_funcs]
        file_total = sum(complexities)
        file_avg = round(file_total / len(complexities), 2) if complexities else 0
        file_max = max(complexities) if complexities else 0

        mi_value = mi_info.get('mi', 100.0) if isinstance(mi_info, dict) else 100.0
        mi_rank = mi_info.get('rank', 'A') if isinstance(mi_info, dict) else 'A'

        files.append(
            FileComplexity(
                path=filepath,
                function_count=len(cc_funcs),
                total_complexity=file_total,
                avg_complexity=file_avg,
                max_complexity=file_max,
                maintainability_index=round(mi_value, 2),
                maintainability_rank=mi_rank,
                functions=functions,
            )
        )

        total_complexity += file_total
        total_mi += mi_value

    duration = time.perf_counter() - start_time

    avg_complexity = round(total_complexity / len(files), 2) if files else 0
    avg_maintainability = round(total_mi / len(files), 2) if files else 0

    return RadonCollectEvent(
        timestamp=dt.datetime.now(dt.UTC),
        project=project,
        branch=branch,
        files=files,
        total_files=len(files),
        avg_complexity=avg_complexity,
        avg_maintainability=avg_maintainability,
        duration_seconds=round(duration, 3),
    )
