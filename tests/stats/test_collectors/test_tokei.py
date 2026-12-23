"""Tests for tokei collector schema and runner."""

from __future__ import annotations

import datetime as dt
from pathlib import Path
from unittest.mock import MagicMock
from unittest.mock import patch

from stats.collectors.tokei import run
from stats.schemas.collectors.tokei import TokeiCollectEvent

FIXTURES_DIR = Path(__file__).parent.parent / 'fixtures' / 'tool_outputs'


class TestTokeiSchema:
    """Tests for TokeiCollectEvent schema."""

    def test_tokei_collect_event_type(self) -> None:
        event = TokeiCollectEvent(
            timestamp=dt.datetime.now(dt.UTC),
            project='life',
            branch='master',
            languages={},
            total_code=1000,
            total_comments=50,
            total_blanks=100,
            total_files=10,
            duration_seconds=0.5,
        )

        assert event.type == 'collect.tokei'


class TestTokeiRunner:
    """Tests for tokei collector runner."""

    def test_tokei_runner_returns_typed_event(self) -> None:
        """Test runner returns TokeiCollectEvent."""
        sample_output = (FIXTURES_DIR / 'tokei_sample.json').read_text()

        with patch('subprocess.run') as mock_run:
            mock_run.return_value = MagicMock(
                returncode=0,
                stdout=sample_output,
                stderr='',
            )

            event = run('master', 'life')

            assert isinstance(event, TokeiCollectEvent)
            assert 'Python' in event.languages
            assert event.languages['Python'].code == 8789

    def test_tokei_runner_calculates_totals(self) -> None:
        """Test runner calculates totals correctly."""
        sample_output = (FIXTURES_DIR / 'tokei_sample.json').read_text()

        with patch('subprocess.run') as mock_run:
            mock_run.return_value = MagicMock(
                returncode=0,
                stdout=sample_output,
                stderr='',
            )

            event = run('master', 'life')

            # Sum of Python (8789) + JS (296) + HTML (2752) + CSS (10111)
            assert event.total_code == 21948

    def test_tokei_runner_parses_files(self) -> None:
        """Test runner parses file details."""
        sample_output = (FIXTURES_DIR / 'tokei_sample.json').read_text()

        with patch('subprocess.run') as mock_run:
            mock_run.return_value = MagicMock(
                returncode=0,
                stdout=sample_output,
                stderr='',
            )

            event = run('master', 'life')

            python_files = event.languages['Python'].files
            assert len(python_files) == 2
            assert python_files[0].name == 'life/api/main.py'
