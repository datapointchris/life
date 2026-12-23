"""Tests for dependencies collector schema and runner."""

from __future__ import annotations

import datetime as dt
from unittest.mock import MagicMock
from unittest.mock import patch

from stats.collectors.dependencies import run
from stats.schemas.collectors.dependencies import DependenciesCollectEvent


class TestDependenciesSchema:
    """Tests for DependenciesCollectEvent schema."""

    def test_dependencies_collect_event_type(self) -> None:
        event = DependenciesCollectEvent(
            timestamp=dt.datetime.now(dt.UTC),
            project='life',
            branch='master',
            dependencies=[],
            total_count=0,
            duration_seconds=0.5,
        )

        assert event.type == 'collect.dependencies'


class TestDependenciesRunner:
    """Tests for dependencies collector runner."""

    def test_dependencies_runner_parses_output(self) -> None:
        """Test runner parses uv pip list output."""
        mock_output = 'pydantic==2.0.0\nfastapi==0.100.0\n'

        with patch('subprocess.run') as mock_run:
            mock_run.return_value = MagicMock(
                returncode=0,
                stdout=mock_output,
                stderr='',
            )

            event = run('master', 'life')

            assert isinstance(event, DependenciesCollectEvent)
            assert event.total_count == 2
            assert event.dependencies[0].name == 'pydantic'
