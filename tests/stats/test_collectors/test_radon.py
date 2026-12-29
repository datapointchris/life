"""Tests for radon collector."""

from __future__ import annotations

import datetime as dt
import tempfile
from pathlib import Path
from unittest.mock import MagicMock
from unittest.mock import patch

from stats.collectors.radon import run
from stats.schemas.collectors.radon import RadonCollectEvent


class TestRadonSchema:
    """Tests for RadonCollectEvent schema."""

    def test_radon_collect_event_type(self) -> None:
        event = RadonCollectEvent(
            timestamp=dt.datetime.now(dt.UTC),
            project='life',
            branch='master',
            files=[],
            total_files=0,
            avg_complexity=0,
            avg_maintainability=0,
            duration_seconds=0.5,
        )

        assert event.type == 'collect.radon'


class TestRadonRunner:
    """Tests for radon collector runner."""

    def test_radon_runner_parses_output(self) -> None:
        """Test runner parses radon JSON output."""
        with tempfile.TemporaryDirectory() as tmpdir:
            # Create a test Python file
            test_file = Path(tmpdir) / 'test.py'
            test_file.write_text('def main():\n    pass\n')

            cc_output = f'{{"{test_file}": [{{"name": "main", "complexity": 1, "rank": "A", "lineno": 1}}]}}'
            mi_output = f'{{"{test_file}": {{"mi": 100.0, "rank": "A"}}}}'

            # cc and mi are started together and read afterwards, so the mock has
            # to hand back processes rather than finished results.
            with patch('subprocess.Popen') as mock_popen:
                mock_popen.side_effect = [
                    MagicMock(returncode=0, communicate=MagicMock(return_value=(cc_output, ''))),
                    MagicMock(returncode=0, communicate=MagicMock(return_value=(mi_output, ''))),
                ]

                event = run('master', 'life', tmpdir, cache_path=Path(tmpdir) / 'radon-cache.json')

                assert event is not None
                assert isinstance(event, RadonCollectEvent)
                assert event.total_files == 1
                assert event.files[0].maintainability_index == 100.0

    def test_radon_runner_returns_none_for_no_python_files(self) -> None:
        """Test runner returns None when no Python files found."""
        with tempfile.TemporaryDirectory() as tmpdir:
            # Empty directory with no Python files
            event = run('master', 'life', tmpdir)

            assert event is None
