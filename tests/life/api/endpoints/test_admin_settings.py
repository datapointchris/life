from fastapi import status
from sqlalchemy import select

from life import models
from tests.util import show_status_and_response

ENDPOINT = '/admin/settings'


def stored_is_signup_open(session) -> bool:
    return session.scalars(select(models.AdminSettings.is_signup_open)).one()


def test_an_admin_opens_signups(txn_api_logged_in_admin):
    client, session = txn_api_logged_in_admin
    response = client.patch(ENDPOINT, json={'is_signup_open': True})
    assert response.status_code == status.HTTP_200_OK, show_status_and_response(response)
    assert response.json() == {'is_signup_open': True}
    assert client.get(ENDPOINT).json() == {'is_signup_open': True}
    assert stored_is_signup_open(session) is True


def test_an_anonymous_caller_cannot_open_signups(txn_api):
    client, session = txn_api
    response = client.patch(ENDPOINT, json={'is_signup_open': True})
    assert response.status_code == status.HTTP_401_UNAUTHORIZED, show_status_and_response(response)
    assert stored_is_signup_open(session) is False
