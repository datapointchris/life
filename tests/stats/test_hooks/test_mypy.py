"""Tests for mypy hook schema and runner."""

from __future__ import annotations

import datetime as dt
from pathlib import Path
from unittest.mock import MagicMock
from unittest.mock import patch

from stats.hooks.mypy import parse_mypy_output
from stats.hooks.mypy import run
from stats.schemas.hooks.mypy import MypyHookEvent

FIXTURES_DIR = Path(__file__).parent.parent / 'fixtures' / 'tool_outputs'


class TestMypySchema:
    """Tests for MypyHookEvent schema."""

    def test_mypy_hook_event_type(self) -> None:
        event = MypyHookEvent(
            timestamp=dt.datetime.now(dt.UTC),
            project='life',
            branch='master',
            status='passed',
            exit_code=0,
            errors=[],
            files_checked=['test.py'],
            duration_seconds=0.5,
        )

        assert event.type == 'hook.mypy'


class TestMypyRunner:
    """Tests for mypy hook runner."""

    def test_mypy_runner_returns_typed_event_clean(self) -> None:
        """Test runner returns MypyHookEvent for clean output."""
        clean_output = (FIXTURES_DIR / 'mypy_clean.txt').read_text()

        with patch('subprocess.run') as mock_run:
            mock_run.return_value = MagicMock(
                returncode=0,
                stdout=clean_output,
                stderr='',
            )

            event = run(['test.py'], 'master', 'life')

            assert isinstance(event, MypyHookEvent)
            assert event.status == 'passed'
            assert event.exit_code == 0

    def test_mypy_runner_parses_errors(self) -> None:
        """Test runner parses errors from mypy output."""
        errors_output = (FIXTURES_DIR / 'mypy_with_errors.txt').read_text()

        with patch('subprocess.run') as mock_run:
            mock_run.return_value = MagicMock(
                returncode=1,
                stdout=errors_output,
                stderr='',
            )

            event = run(['test.py'], 'master', 'life')

            assert isinstance(event, MypyHookEvent)
            assert event.status == 'failed'
            assert len(event.errors) == 2
            assert event.errors[0].severity == 'error'
            assert event.errors[0].code == 'operator'

    def test_mypy_runner_skips_notes(self) -> None:
        """Test runner skips note-level messages."""
        output = """test.py:10: note: This is a note  [annotation-unchecked]
test.py:15: error: Actual error  [return-value]"""

        errors = parse_mypy_output(output)

        # Should only have the error, not the note
        assert len(errors) == 1
        assert errors[0].severity == 'error'
