"""Tests for project-specific hooks (code-sync, generate-fixture-diagrams, validate-html)."""

from __future__ import annotations

import datetime as dt
from pathlib import Path
from unittest.mock import MagicMock
from unittest.mock import patch

from stats.hooks import code_sync
from stats.hooks import generate_fixture_diagrams
from stats.hooks import validate_html
from stats.schemas.hooks.project import CodeSyncHookEvent
from stats.schemas.hooks.project import GenerateFixtureDiagramsHookEvent
from stats.schemas.hooks.project import ValidateHtmlHookEvent

FIXTURES_DIR = Path(__file__).parent.parent / 'fixtures' / 'tool_outputs'


class TestCodeSyncSchema:
    """Tests for CodeSyncHookEvent schema."""

    def test_code_sync_hook_event_type(self) -> None:
        event = CodeSyncHookEvent(
            timestamp=dt.datetime.now(dt.UTC),
            project='life',
            branch='master',
            status='passed',
            exit_code=0,
            files_checked=['docs/guide.md'],
            duration_seconds=1.0,
        )

        assert event.type == 'hook.code-sync'


class TestCodeSyncRunner:
    """Tests for code-sync hook runner."""

    def test_code_sync_runner_runs_command(self) -> None:
        with patch('subprocess.run') as mock_run:
            mock_run.return_value = MagicMock(returncode=0, stdout='', stderr='')

            event = code_sync.run(['docs/guide.md'], 'master', 'life')

            assert isinstance(event, CodeSyncHookEvent)
            assert event.status == 'passed'

    def test_code_sync_runner_failed(self) -> None:
        """Test runner returns failed event for out-of-sync code blocks."""
        with patch('subprocess.run') as mock_run:
            mock_run.return_value = MagicMock(
                returncode=1,
                stdout='Code block out of sync in docs/api.md:15',
                stderr='',
            )

            event = code_sync.run(['docs/api.md'], 'master', 'life')

            assert isinstance(event, CodeSyncHookEvent)
            assert event.status == 'failed'
            assert event.exit_code == 1


class TestGenerateFixtureDiagramsSchema:
    """Tests for GenerateFixtureDiagramsHookEvent schema."""

    def test_generate_fixture_diagrams_hook_event_type(self) -> None:
        event = GenerateFixtureDiagramsHookEvent(
            timestamp=dt.datetime.now(dt.UTC),
            project='life',
            branch='master',
            status='passed',
            exit_code=0,
            files_checked=['tests/conftest.py'],
            duration_seconds=0.5,
        )

        assert event.type == 'hook.generate-fixture-diagrams'


class TestGenerateFixtureDiagramsRunner:
    """Tests for generate-fixture-diagrams hook runner."""

    def test_generate_fixture_diagrams_runner_skips_irrelevant(self) -> None:
        event = generate_fixture_diagrams.run(['main.py'], 'master', 'life')

        assert event.status == 'passed'
        assert not event.files_checked

    def test_generate_fixture_diagrams_runner_clean(self) -> None:
        """Test runner returns passed event for up-to-date diagrams."""
        with patch('subprocess.run') as mock_run:
            mock_run.return_value = MagicMock(
                returncode=0,
                stdout='Diagrams are up to date.',
                stderr='',
            )

            event = generate_fixture_diagrams.run(['tests/conftest.py'], 'master', 'life')

            assert isinstance(event, GenerateFixtureDiagramsHookEvent)
            assert event.status == 'passed'
            assert event.exit_code == 0

    def test_generate_fixture_diagrams_runner_failed(self) -> None:
        """Test runner returns failed event for outdated diagrams."""
        with patch('subprocess.run') as mock_run:
            mock_run.return_value = MagicMock(
                returncode=1,
                stdout='Diagrams need regeneration.',
                stderr='',
            )

            event = generate_fixture_diagrams.run(['tests/conftest.py'], 'master', 'life')

            assert isinstance(event, GenerateFixtureDiagramsHookEvent)
            assert event.status == 'failed'
            assert event.exit_code == 1


class TestValidateHtmlSchema:
    """Tests for ValidateHtmlHookEvent schema."""

    def test_validate_html_hook_event_type(self) -> None:
        event = ValidateHtmlHookEvent(
            timestamp=dt.datetime.now(dt.UTC),
            project='life',
            branch='master',
            status='passed',
            exit_code=0,
            issues=[],
            files_checked=['templates/index.html'],
            duration_seconds=0.5,
        )

        assert event.type == 'hook.validate-html'


class TestValidateHtmlRunner:
    """Tests for validate-html hook runner."""

    def test_validate_html_runner_parses_issues(self) -> None:
        issues_output = (FIXTURES_DIR / 'validate_html_with_issues.txt').read_text()

        with patch('subprocess.run') as mock_run:
            mock_run.return_value = MagicMock(
                returncode=1,
                stdout=issues_output,
                stderr='',
            )

            event = validate_html.run(['life/app/templates/books/index.html'], 'master', 'life')

            assert isinstance(event, ValidateHtmlHookEvent)
            assert event.status == 'failed'
            assert len(event.issues) == 2
            assert event.issues[0].file == 'life/app/templates/books/index.html'
            assert event.issues[0].line == 15
            assert event.issues[0].level == 'ERROR'
            assert event.issues[1].file == 'life/app/templates/books/add.html'
            assert event.issues[1].level == 'WARNING'

    def test_validate_html_runner_clean(self) -> None:
        """Test runner returns passed event for valid HTML."""
        clean_output = (FIXTURES_DIR / 'validate_html_clean.txt').read_text()

        with patch('subprocess.run') as mock_run:
            mock_run.return_value = MagicMock(
                returncode=0,
                stdout=clean_output,
                stderr='',
            )

            event = validate_html.run(['life/app/templates/books/index.html'], 'master', 'life')

            assert isinstance(event, ValidateHtmlHookEvent)
            assert event.status == 'passed'
            assert not event.issues

    def test_validate_html_runner_skips_non_html(self) -> None:
        event = validate_html.run(['main.py'], 'master', 'life')

        assert event.status == 'passed'
        assert not event.files_checked
