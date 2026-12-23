"""Tests for shellcheck hook schema and runner."""

from __future__ import annotations

import datetime as dt
import json
from pathlib import Path
from unittest.mock import MagicMock
from unittest.mock import patch

from stats.hooks.shellcheck import run
from stats.schemas.hooks.shellcheck import ShellcheckComment
from stats.schemas.hooks.shellcheck import ShellcheckHookEvent

FIXTURES_DIR = Path(__file__).parent.parent / 'fixtures' / 'tool_outputs'


class TestShellcheckSchema:
    """Tests for ShellcheckHookEvent schema."""

    def test_shellcheck_comment_schema_parses_real_output(self) -> None:
        """Test that ShellcheckComment can parse real shellcheck output."""
        data = json.loads((FIXTURES_DIR / 'shellcheck_with_issues.json').read_text())
        comments = data.get('comments', [])

        if not comments:
            return

        comment = ShellcheckComment.model_validate(comments[0])

        assert comment.code == 2086
        assert comment.level == 'info'
        assert comment.message is not None
        assert comment.fix is not None
        assert len(comment.fix.replacements) == 2

    def test_shellcheck_hook_event_type(self) -> None:
        event = ShellcheckHookEvent(
            timestamp=dt.datetime.now(dt.UTC),
            project='life',
            branch='master',
            status='passed',
            exit_code=0,
            comments=[],
            files_checked=['deploy.sh'],
            duration_seconds=0.5,
        )

        assert event.type == 'hook.shellcheck'


class TestShellcheckRunner:
    """Tests for shellcheck hook runner."""

    def test_shellcheck_runner_returns_typed_event_clean(self) -> None:
        """Test runner returns ShellcheckHookEvent for clean output."""
        clean_output = (FIXTURES_DIR / 'shellcheck_clean.json').read_text()

        with patch('subprocess.run') as mock_run:
            mock_run.return_value = MagicMock(
                returncode=0,
                stdout=clean_output,
                stderr='',
            )

            event = run(['deploy.sh'], 'master', 'life')

            assert isinstance(event, ShellcheckHookEvent)
            assert event.status == 'passed'
            assert event.exit_code == 0
            assert not event.comments

    def test_shellcheck_runner_parses_comments(self) -> None:
        """Test runner parses comments from shellcheck output."""
        issues_output = (FIXTURES_DIR / 'shellcheck_with_issues.json').read_text()

        with patch('subprocess.run') as mock_run:
            mock_run.return_value = MagicMock(
                returncode=1,
                stdout=issues_output,
                stderr='',
            )

            event = run(['deploy.sh'], 'master', 'life')

            assert isinstance(event, ShellcheckHookEvent)
            assert event.status == 'failed'
            assert len(event.comments) == 2
            assert event.comments[0].code == 2086

    def test_shellcheck_runner_skips_non_shell_files(self) -> None:
        """Test runner skips non-shell files."""
        event = run(['test.py', 'main.js'], 'master', 'life')

        assert event.status == 'passed'
        assert not event.files_checked
