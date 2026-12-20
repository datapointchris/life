"""Tests for admin smoke test endpoint."""

from unittest.mock import patch

from fastapi import status

from life.api import API_PREFIX
from tests.util import show_status_and_response

SMOKE_ENDPOINT = '/admin/smoke-tests'


class TestSmokeTestAuth:
    """Test smoke test endpoint authentication."""

    def test_smoke_unauthenticated(self, test_api):
        response = test_api.post(SMOKE_ENDPOINT)
        assert response.status_code == status.HTTP_401_UNAUTHORIZED, show_status_and_response(response)


class TestSmokeTests:
    """Test smoke test endpoint responses."""

    @patch('life.api.endpoints.admin.get_docker_containers')
    def test_smoke_all_endpoints_pass(self, mock_docker, test_api_logged_in_admin):
        mock_docker.return_value = []
        response = test_api_logged_in_admin.post(SMOKE_ENDPOINT)
        assert response.status_code == status.HTTP_200_OK, show_status_and_response(response)
        data = response.json()
        failed = [r for r in data['results'] if not r['passed']]
        assert data['failed'] == 0, f'Failed endpoints: {[(r["path"], r["status_code"], r.get("error")) for r in failed]}'

    @patch('life.api.endpoints.admin.get_docker_containers')
    def test_smoke_discovers_core_endpoints(self, mock_docker, test_api_logged_in_admin):
        """Verify autodiscovery isn't filtering too aggressively."""
        mock_docker.return_value = []
        response = test_api_logged_in_admin.post(SMOKE_ENDPOINT)
        data = response.json()
        paths = {r['path'] for r in data['results']}
        assert '/health' in paths
        assert f'{API_PREFIX}/tasks' in paths
        assert f'{API_PREFIX}/articles' in paths
        assert f'{API_PREFIX}/books' in paths
