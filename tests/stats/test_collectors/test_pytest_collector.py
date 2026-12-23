"""Tests for pytest collector schema and runner."""

from __future__ import annotations

import datetime as dt
from pathlib import Path

from stats.collectors.pytest_collector import run
from stats.schemas.collectors.pytest_collector import PytestCollectEvent
from stats.schemas.collectors.pytest_collector import PytestSummary

FIXTURES_DIR = Path(__file__).parent.parent / 'fixtures' / 'tool_outputs'


class TestPytestSchema:
    """Tests for PytestCollectEvent schema."""

    def test_pytest_collect_event_type(self) -> None:
        event = PytestCollectEvent(
            timestamp=dt.datetime.now(dt.UTC),
            project='life',
            branch='master',
            summary=PytestSummary(passed=100, total=100),
            tests=[],
            duration_seconds=10.5,
            exit_code=0,
        )

        assert event.type == 'collect.pytest'


class TestPytestRunner:
    """Tests for pytest collector runner."""

    def test_pytest_runner_returns_typed_event(self) -> None:
        """Test runner returns PytestCollectEvent."""
        json_path = FIXTURES_DIR / 'pytest_report.json'
        event = run('master', 'life', str(json_path))

        assert event is not None
        assert isinstance(event, PytestCollectEvent)
        assert event.summary.passed == 548

    def test_pytest_runner_parses_tests(self) -> None:
        """Test runner parses test details."""
        json_path = FIXTURES_DIR / 'pytest_report.json'
        event = run('master', 'life', str(json_path))

        assert event is not None
        assert len(event.tests) == 4
        assert event.tests[0].outcome == 'passed'

    def test_pytest_runner_returns_none_for_missing_file(self) -> None:
        """Test runner returns None if file doesn't exist."""
        event = run('master', 'life', '/nonexistent/path.json')

        assert event is None

    def test_pytest_runner_parses_failed_tests(self) -> None:
        """Test runner parses failed test details."""
        json_path = FIXTURES_DIR / 'pytest_report.json'
        event = run('master', 'life', str(json_path))

        assert event is not None
        failed_tests = [t for t in event.tests if t.outcome == 'failed']
        assert len(failed_tests) == 1
        assert failed_tests[0].call is not None
        assert failed_tests[0].call.longrepr is not None
