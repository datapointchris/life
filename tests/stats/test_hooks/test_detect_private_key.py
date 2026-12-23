"""Tests for detect-private-key hook schema and runner."""

from __future__ import annotations

import datetime as dt
from pathlib import Path
from unittest.mock import MagicMock
from unittest.mock import patch

from stats.hooks.detect_private_key import run
from stats.schemas.hooks.detect_private_key import DetectPrivateKeyHookEvent

FIXTURES_DIR = Path(__file__).parent.parent / 'fixtures' / 'tool_outputs'


class TestDetectPrivateKeySchema:
    """Tests for DetectPrivateKeyHookEvent schema."""

    def test_detect_private_key_event_type(self) -> None:
        event = DetectPrivateKeyHookEvent(
            timestamp=dt.datetime.now(dt.UTC),
            project='life',
            branch='master',
            status='passed',
            exit_code=0,
            issues=[],
            files_checked=['README.md', 'pyproject.toml'],
            duration_seconds=0.05,
        )

        assert event.type == 'hook.detect-private-key'


class TestDetectPrivateKeyRunner:
    """Tests for detect-private-key hook runner."""

    def test_runner_returns_typed_event_clean(self) -> None:
        """Test runner returns DetectPrivateKeyHookEvent for clean output."""
        clean_output = (FIXTURES_DIR / 'detect_private_key_clean.txt').read_text()

        with patch('subprocess.run') as mock_run:
            mock_run.return_value = MagicMock(
                returncode=0,
                stdout=clean_output,
                stderr='',
            )

            event = run(['README.md'], 'master', 'life')

            assert isinstance(event, DetectPrivateKeyHookEvent)
            assert event.status == 'passed'
            assert event.exit_code == 0
            assert not event.issues

    def test_runner_parses_detected_keys(self) -> None:
        """Test runner parses detected private keys from output."""
        issues_output = (FIXTURES_DIR / 'detect_private_key_with_issues.txt').read_text()

        with patch('subprocess.run') as mock_run:
            mock_run.return_value = MagicMock(
                returncode=1,
                stdout=issues_output,
                stderr='',
            )

            event = run(['certs/dev.key', 'certs/test.key'], 'master', 'life')

            assert isinstance(event, DetectPrivateKeyHookEvent)
            assert event.status == 'failed'
            assert len(event.issues) == 2
            assert event.issues[0].path == 'deploy-containers/traefik/certs/dev.key'
            assert event.issues[1].path == 'deploy-containers/traefik/certs/test.key'

    def test_runner_empty_files_returns_passed(self) -> None:
        """Test runner returns passed event when no files provided."""
        event = run([], 'master', 'life')

        assert isinstance(event, DetectPrivateKeyHookEvent)
        assert event.status == 'passed'
        assert event.exit_code == 0
        assert not event.issues
        assert not event.files_checked
