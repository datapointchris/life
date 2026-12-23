"""Tests for coverage collector schema and runner."""

from __future__ import annotations

import datetime as dt
import json
import tempfile

from stats.collectors.coverage import run
from stats.schemas.collectors.coverage import CoverageCollectEvent
from stats.schemas.collectors.coverage import CoverageSummary


class TestCoverageSchema:
    """Tests for CoverageCollectEvent schema."""

    def test_coverage_collect_event_type(self) -> None:
        event = CoverageCollectEvent(
            timestamp=dt.datetime.now(dt.UTC),
            project='life',
            branch='master',
            summary=CoverageSummary(
                covered_lines=1000,
                missing_lines=100,
                excluded_lines=50,
                percent_covered=90.91,
                num_files=25,
            ),
            files=[],
            duration_seconds=0.5,
        )

        assert event.type == 'collect.coverage'


class TestCoverageRunner:
    """Tests for coverage collector runner."""

    def test_coverage_runner_returns_none_for_missing_file(self) -> None:
        """Test runner returns None if file doesn't exist."""
        event = run('master', 'life', '/nonexistent/coverage.json')
        assert event is None

    def test_coverage_runner_parses_json(self) -> None:
        """Test runner parses coverage JSON correctly."""
        coverage_data = {
            'totals': {
                'covered_lines': 1000,
                'missing_lines': 100,
                'excluded_lines': 50,
                'percent_covered': 90.91,
                'num_files': 2,
            },
            'files': {
                'src/main.py': {
                    'summary': {
                        'covered_lines': 500,
                        'missing_lines': 50,
                        'excluded_lines': 25,
                        'percent_covered': 90.91,
                    }
                }
            },
        }

        with tempfile.NamedTemporaryFile(mode='w', suffix='.json', delete=False) as f:
            json.dump(coverage_data, f)
            f.flush()

            event = run('master', 'life', f.name)

            assert event is not None
            assert isinstance(event, CoverageCollectEvent)
            assert event.summary.covered_lines == 1000
            assert len(event.files) == 1
