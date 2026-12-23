"""Tests for docker collector schema."""

from __future__ import annotations

import datetime as dt

from stats.schemas.collectors.docker import DockerCollectEvent


class TestDockerSchema:
    """Tests for DockerCollectEvent schema."""

    def test_docker_collect_event_type(self) -> None:
        event = DockerCollectEvent(
            timestamp=dt.datetime.now(dt.UTC),
            project='life',
            branch='master',
            images=[],
            containers=[],
            duration_seconds=0.5,
        )

        assert event.type == 'collect.docker'
