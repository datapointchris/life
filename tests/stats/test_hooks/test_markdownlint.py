"""Tests for markdownlint hook schema and runner."""

from __future__ import annotations

import datetime as dt
from pathlib import Path
from unittest.mock import MagicMock
from unittest.mock import patch

from stats.hooks.markdownlint import run
from stats.schemas.hooks.markdownlint import MarkdownlintHookEvent

FIXTURES_DIR = Path(__file__).parent.parent / 'fixtures' / 'tool_outputs'


class TestMarkdownlintSchema:
    """Tests for MarkdownlintHookEvent schema."""

    def test_markdownlint_hook_event_type(self) -> None:
        event = MarkdownlintHookEvent(
            timestamp=dt.datetime.now(dt.UTC),
            project='life',
            branch='master',
            status='passed',
            exit_code=0,
            issues=[],
            files_checked=['README.md'],
            duration_seconds=0.5,
        )

        assert event.type == 'hook.markdownlint'


class TestMarkdownlintRunner:
    """Tests for markdownlint hook runner."""

    def test_markdownlint_runner_returns_typed_event_clean(self) -> None:
        """Test runner returns MarkdownlintHookEvent for clean output."""
        clean_output = (FIXTURES_DIR / 'markdownlint_clean.json').read_text()

        with patch('subprocess.run') as mock_run:
            mock_run.return_value = MagicMock(
                returncode=0,
                stdout=clean_output,
                stderr='',
            )

            event = run(['README.md'], 'master', 'life')

            assert isinstance(event, MarkdownlintHookEvent)
            assert event.status == 'passed'
            assert event.exit_code == 0
            assert not event.issues

    def test_markdownlint_runner_parses_issues(self) -> None:
        """Test runner parses issues from markdownlint JSON output."""
        issues_output = (FIXTURES_DIR / 'markdownlint_with_issues.json').read_text()

        with patch('subprocess.run') as mock_run:
            mock_run.return_value = MagicMock(
                returncode=1,
                stdout=issues_output,
                stderr='',
            )

            event = run(['docs/README.md', 'CHANGELOG.md'], 'master', 'life')

            assert isinstance(event, MarkdownlintHookEvent)
            assert event.status == 'failed'
            assert len(event.issues) == 3
            assert event.issues[0].file_name == 'docs/README.md'
            assert 'MD041' in event.issues[0].rule_names
            assert event.issues[1].rule_description == 'Trailing spaces'
            assert event.issues[2].severity == 'warning'

    def test_markdownlint_runner_measures_duration(self) -> None:
        """Test runner measures execution duration."""
        with patch('subprocess.run') as mock_run:
            mock_run.return_value = MagicMock(
                returncode=0,
                stdout='',
                stderr='',
            )

            event = run(['README.md'], 'master', 'life')

            assert event.duration_seconds >= 0

    def test_markdownlint_runner_handles_empty_files_list(self) -> None:
        """Test runner handles empty files list gracefully."""
        event = run([], 'master', 'life')

        assert isinstance(event, MarkdownlintHookEvent)
        assert event.status == 'passed'
        assert event.exit_code == 0
        assert not event.issues
        assert not event.files_checked

    def test_markdownlint_runner_filters_markdown_files(self) -> None:
        """Test runner only checks markdown files."""
        with patch('subprocess.run') as mock_run:
            mock_run.return_value = MagicMock(
                returncode=0,
                stdout='',
                stderr='',
            )

            event = run(['README.md', 'main.py', 'docs/guide.md', 'config.yaml'], 'master', 'life')

            # Should only check .md files
            assert event.files_checked == ['README.md', 'docs/guide.md']
