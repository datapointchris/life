"""Tests for the admin config endpoint."""

from fastapi import status

from tests.util import show_status_and_response

CONFIG_ENDPOINT = '/admin/config'


class TestEnvironmentConfig:
    """Test environment config endpoint."""

    def test_config_returns_sections(self, test_api_logged_in_admin):
        response = test_api_logged_in_admin.get(CONFIG_ENDPOINT)
        assert response.status_code == status.HTTP_200_OK, show_status_and_response(response)
        data = response.json()
        assert isinstance(data, list)
        assert len(data) > 0
        section_names = [s['name'] for s in data]
        assert 'auth' in section_names
        assert 'postgres' in section_names

    def test_config_masks_secrets(self, test_api_logged_in_admin):
        response = test_api_logged_in_admin.get(CONFIG_ENDPOINT)
        data = response.json()
        auth_section = next(s for s in data if s['name'] == 'auth')
        assert auth_section['settings']['edge_secret'] == '***MASKED***'

    def test_config_shows_non_sensitive_values(self, test_api_logged_in_admin):
        response = test_api_logged_in_admin.get(CONFIG_ENDPOINT)
        data = response.json()
        general_section = next(s for s in data if s['name'] == '_general')
        assert general_section['settings']['ENVIRONMENT'] == 'testing'
