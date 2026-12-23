"""Tests for CommitEvent schema."""

from __future__ import annotations

import datetime as dt

from stats.schemas.commit import CommitEvent
from stats.schemas.commit import StagedFile


class TestStagedFile:
    """Tests for StagedFile schema."""

    def test_staged_file_all_statuses(self) -> None:
        """Test StagedFile accepts all valid statuses."""
        for status in ('added', 'modified', 'deleted', 'renamed'):
            StagedFile(
                path='test.py',
                status=status,  # type: ignore[arg-type]
                lines_added=10,
                lines_removed=5,
            )


class TestCommitEvent:
    """Tests for CommitEvent schema."""

    def test_commit_event_has_type(self) -> None:
        """Test CommitEvent has correct type literal."""
        event = CommitEvent(
            timestamp=dt.datetime.now(dt.UTC),
            project='life',
            branch='master',
            hash='abc123def456789012345678901234567890abcd',
            short_hash='abc123d',
            message='feat: add new feature',
            author='Chris Birch',
            email='datapointchris@gmail.com',
            files_changed=3,
            insertions=100,
            deletions=50,
            staged_files=[],
        )

        assert event.type == 'commit'
