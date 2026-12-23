"""Tests for refurb hook schema and runner."""

from __future__ import annotations

import datetime as dt
from pathlib import Path
from unittest.mock import MagicMock
from unittest.mock import patch

from stats.hooks.refurb import run
from stats.schemas.hooks.refurb import RefurbHookEvent

FIXTURES_DIR = Path(__file__).parent.parent / 'fixtures' / 'tool_outputs'


class TestRefurbSchema:
    """Tests for RefurbHookEvent schema."""

    def test_refurb_hook_event_type(self) -> None:
        event = RefurbHookEvent(
            timestamp=dt.datetime.now(dt.UTC),
            project='life',
            branch='master',
            status='passed',
            exit_code=0,
            issues=[],
            files_checked=['life/api/main.py'],
            duration_seconds=0.5,
        )

        assert event.type == 'hook.refurb'


class TestRefurbRunner:
    """Tests for refurb hook runner."""

    def test_refurb_runner_returns_typed_event_clean(self) -> None:
        """Test runner returns RefurbHookEvent for clean output."""
        clean_output = (FIXTURES_DIR / 'refurb_clean.txt').read_text()

        with patch('subprocess.run') as mock_run:
            mock_run.return_value = MagicMock(
                returncode=0,
                stdout=clean_output,
                stderr='',
            )

            event = run(['test.py'], 'master', 'life')

            assert isinstance(event, RefurbHookEvent)
            assert event.status == 'passed'
            assert event.exit_code == 0
            assert not event.issues

    def test_refurb_runner_parses_issues(self) -> None:
        """Test runner parses issues from refurb output."""
        issues_output = (FIXTURES_DIR / 'refurb_with_issues.txt').read_text()

        with patch('subprocess.run') as mock_run:
            mock_run.return_value = MagicMock(
                returncode=1,
                stdout=issues_output,
                stderr='',
            )

            event = run(['test.py'], 'master', 'life')

            assert isinstance(event, RefurbHookEvent)
            assert event.status == 'failed'
            assert len(event.issues) == 3
            assert event.issues[0].code == 'FURB110'
            assert event.issues[0].path == 'life/api/main.py'
            assert event.issues[0].line == 6
            assert event.issues[0].column == 14
            assert event.issues[1].code == 'FURB146'
            assert event.issues[2].code == 'FURB103'

    def test_refurb_runner_measures_duration(self) -> None:
        """Test runner measures execution duration."""
        with patch('subprocess.run') as mock_run:
            mock_run.return_value = MagicMock(
                returncode=0,
                stdout='',
                stderr='',
            )

            event = run(['test.py'], 'master', 'life')

            assert event.duration_seconds >= 0

    def test_refurb_runner_handles_empty_files_list(self) -> None:
        """Test runner handles empty files list gracefully."""
        event = run([], 'master', 'life')

        assert isinstance(event, RefurbHookEvent)
        assert event.status == 'passed'
        assert event.exit_code == 0
        assert not event.issues
        assert not event.files_checked
