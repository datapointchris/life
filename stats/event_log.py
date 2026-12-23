"""Read events.jsonl from its end, so finding recent events costs the same however long the log is."""

from __future__ import annotations

import os
from collections.abc import Iterable
from collections.abc import Iterator
from pathlib import Path

BLOCK_BYTES = 64 * 1024


def lines_newest_first(events_path: str | Path) -> Iterator[str]:
    """Yield the log's lines from the last to the first, without the blank ones.

    A block is read only once the caller has taken every line after it, so a
    caller that stops early never reads the rest of the file.
    """
    path = Path(events_path)
    if not path.exists():
        return

    with path.open('rb') as f:
        position = f.seek(0, os.SEEK_END)
        # The later parts of the line that the last block began partway through, last part first.
        # Joining them once per line keeps a line of many blocks linear to read.
        line_end: list[bytes] = []
        while position > 0:
            size = min(BLOCK_BYTES, position)
            position = f.seek(position - size)
            line_start, *complete = f.read(size).split(b'\n')
            if complete:
                complete[-1] += b''.join(reversed(line_end))
                line_end = []
                yield from decoded(reversed(complete))
            line_end.append(line_start)
        yield from decoded([b''.join(reversed(line_end))])


def decoded(raw_lines: Iterable[bytes]) -> Iterator[str]:
    """Each line as text, without the blank ones."""
    for raw_line in raw_lines:
        if line := raw_line.decode('utf-8', errors='replace').strip():
            yield line
