"""Who a request is, through the real app and `caller` itself, with no caller overridden.

Bearer tokens are signed by the identity provider stand-in in `tests/conftest.py`, so pyapiauth's
discovery, key read and checks all run.
"""

from contextlib import nullcontext

import pytest
from cryptography.hazmat.primitives.asymmetric import rsa
from fastapi import status
from fastapi.testclient import TestClient
from sqlalchemy import delete
from sqlalchemy import select
from sqlalchemy.exc import OperationalError

from life import models
from life.api.caller import EDGE_SECRET_HEADER
from life.api.main import create_api
from life.person import PersonMissing
from tests.util import show_status_and_response
from tests.utils.database import get_test_runner_settings
from tests.utils.database import test_settings

PERSON = test_settings.auth.person_email
FROM_THE_EDGE = {EDGE_SECRET_HEADER: test_settings.auth.edge_secret}
FORGED_IDENTITY = {
    'Remote-User': 'testloginadmin',
    'Remote-Email': 'testloginadmin@testadmin.com',
    'X-Internal-Service': 'internal-service',
    'X-Service-Key': 'a-key-this-api-never-held',
    'X-Application-ID': 'an-app-this-api-never-named',
    'X-User-ID': '1',
}
NEW_TASK = {'name': 'written by the person', 'category': 'Chore'}


def actor_of(session, table: str, record_id: int) -> str | None:
    """Who inserted the row. `delete_test_data` restarts a table's ids, so an id an earlier module used holds older changes."""
    query = (
        select(models.RecordChange.actor)
        .where(
            models.RecordChange.table_name == table,
            models.RecordChange.record_id == str(record_id),
            models.RecordChange.operation == 'insert',
        )
        .order_by(models.RecordChange.id.desc())
        .limit(1)
    )
    return session.scalars(query).one()


@pytest.mark.parametrize(
    ('headers', 'expected'),
    [
        (FROM_THE_EDGE, status.HTTP_200_OK),
        (FROM_THE_EDGE | FORGED_IDENTITY, status.HTTP_200_OK),
        (FORGED_IDENTITY, status.HTTP_401_UNAUTHORIZED),
        ({}, status.HTTP_401_UNAUTHORIZED),
        ({EDGE_SECRET_HEADER: 'a-secret-the-edge-never-sent'}, status.HTTP_401_UNAUTHORIZED),
    ],
    ids=['edge', 'edge-beside-forged-identity', 'forged-identity-alone', 'nothing', 'wrong-secret'],
)
def test_a_browser_request_is_the_person_whatever_its_headers(txn_api_trusting, headers, expected):
    client, _ = txn_api_trusting
    response = client.get('/users/me', headers=headers)
    assert response.status_code == expected, show_status_and_response(response)
    if expected == status.HTTP_200_OK:
        assert response.json()['email'] == PERSON


def test_a_cli_token_is_the_person_and_a_service_token_its_scopes(txn_api_trusting, identity_provider):
    client, session = txn_api_trusting
    cli = identity_provider.bearer(identity_provider.person_claims())
    service = identity_provider.bearer(identity_provider.service_claims('life.tasks.read', 'life.articles.write'))

    me = client.get('/users/me', headers=cli)
    assert me.status_code == status.HTTP_200_OK, show_status_and_response(me)
    assert me.json()['email'] == PERSON
    task = client.post('/tasks', headers=cli, json=NEW_TASK)
    assert task.status_code == status.HTTP_201_CREATED, show_status_and_response(task)
    assert actor_of(session, 'tasks', task.json()['id']) == PERSON

    listed = client.get(
        '/tasks', headers=service, params={'status': 'completed', 'since': '2026-01-01T00:00:00Z', 'until': '2026-02-01T00:00:00Z'}
    )
    assert listed.status_code == status.HTTP_200_OK, show_status_and_response(listed)
    saved = client.post(
        '/articles',
        headers=service,
        json={
            'title': 'Saved by a service',
            'url': 'https://example.com/caller',
            'save_date': '2026-01-01T00:00:00Z',
            'source_key': 'caller/1',
        },
    )
    assert saved.status_code == status.HTTP_201_CREATED, show_status_and_response(saved)
    assert actor_of(session, 'articles', saved.json()['id']) == 'life-svc-worker'
    for method, url in (('GET', '/users/me'), ('POST', '/tasks')):
        refused = client.request(method, url, headers=service | FROM_THE_EDGE, json=NEW_TASK)
        assert refused.status_code == status.HTTP_403_FORBIDDEN, show_status_and_response(refused)


@pytest.fixture(scope='module')
def foreign_key() -> rsa.RSAPrivateKey:
    return rsa.generate_private_key(public_exponent=65537, key_size=2048)


@pytest.mark.parametrize('kind', ['non-bearer-scheme', 'bearer-not-a-jwt', 'jwt-of-the-wrong-typ', 'forged-signature'])
def test_a_bad_bearer_token_is_refused_and_never_falls_through(txn_api_trusting, identity_provider, foreign_key, kind):
    """Each carries the edge secret too, so falling through to the edge-secret branch would answer 200."""
    client, _ = txn_api_trusting
    claims = identity_provider.person_claims()
    authorization = {
        'non-bearer-scheme': 'Basic dGVzdGxvZ2luYWRtaW46YWRtaW5wYXNzd29yZA==',
        'bearer-not-a-jwt': 'Bearer forged.jwt.value',
        # An id_token from the same issuer carries the same signature and issuer.
        'jwt-of-the-wrong-typ': 'Bearer ' + identity_provider.sign(claims, token_type='JWT'),
        'forged-signature': 'Bearer ' + identity_provider.sign(claims, key=foreign_key),
    }[kind]
    response = client.get('/users/me', headers=FROM_THE_EDGE | {'Authorization': authorization})
    assert response.status_code == status.HTTP_401_UNAUTHORIZED, show_status_and_response(response)


@pytest.mark.parametrize(
    ('method', 'headers', 'expected'),
    [
        ('POST', {'Sec-Fetch-Site': 'cross-site', 'Origin': 'https://elsewhere.example'}, status.HTTP_403_FORBIDDEN),
        ('POST', {'Sec-Fetch-Site': 'same-site', 'Origin': 'https://sibling.ichrisbirch.com'}, status.HTTP_403_FORBIDDEN),
        ('POST', {'Origin': 'https://elsewhere.example'}, status.HTTP_403_FORBIDDEN),
        ('POST', {'Sec-Fetch-Site': 'same-origin', 'Origin': 'http://testserver'}, status.HTTP_201_CREATED),
        ('POST', {'Origin': 'http://testserver'}, status.HTTP_201_CREATED),
        ('POST', {}, status.HTTP_201_CREATED),
        ('GET', {'Sec-Fetch-Site': 'cross-site', 'Origin': 'https://elsewhere.example'}, status.HTTP_200_OK),
    ],
    ids=[
        'cross-site',
        'same-site-sibling',
        'foreign-origin-without-fetch-site',
        'same-origin',
        'own-origin-without-fetch-site',
        'no-browser',
        'cross-site-read',
    ],
)
def test_a_cross_site_write_is_refused_by_origin_and_fetch_site(txn_api_trusting, method, headers, expected):
    client, session = txn_api_trusting
    response = client.request(method, '/tasks', headers=FROM_THE_EDGE | headers, json=NEW_TASK if method == 'POST' else None)
    assert response.status_code == expected, show_status_and_response(response)
    if expected == status.HTTP_403_FORBIDDEN:
        assert session.scalars(select(models.Task).where(models.Task.name == NEW_TASK['name'])).first() is None


def test_production_refuses_to_start_without_an_edge_secret():
    settings = get_test_runner_settings()
    settings.ENVIRONMENT = 'production'
    settings.auth.edge_secret = None
    with pytest.raises(RuntimeError, match='LIFE_EDGE_SECRET'):
        create_api(settings)


def test_the_api_refuses_to_start_on_an_empty_users_table(txn_api, monkeypatch):
    _, session = txn_api
    session.execute(delete(models.User))
    monkeypatch.setattr('life.api.caller.create_session', lambda settings: nullcontext(session))
    with pytest.raises(PersonMissing), TestClient(create_api(get_test_runner_settings())):
        pass


def test_production_refuses_to_start_when_its_database_refuses_the_login():
    settings = get_test_runner_settings()
    settings.ENVIRONMENT = 'production'
    settings.sqlalchemy.password = 'not-the-password'
    with pytest.raises(OperationalError), TestClient(create_api(settings)):
        pass
