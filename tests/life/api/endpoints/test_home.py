from fastapi.testclient import TestClient
from sqlalchemy import create_engine
from sqlalchemy.orm import Session

from life.api.main import create_api
from life.database.session import get_sqlalchemy_session
from tests.util import show_status_and_response
from tests.utils.database import get_test_session
from tests.utils.database import test_settings


def test_read_main(test_api_logged_in):
    response = test_api_logged_in.get('http://testserver/')
    assert response.status_code == 200, show_status_and_response(response)


def unreachable_postgres_session():
    # Port 1 refuses the connection at once, as a Postgres that is not up yet does.
    with Session(create_engine('postgresql+psycopg://nobody@127.0.0.1:1/none')) as session:
        yield session


def test_ready_waits_for_postgres_to_answer_once_and_then_stays_ready():
    # Not entered as a context manager, so the lifespan's job worker never starts and queues nothing.
    api = create_api(settings=test_settings)
    client = TestClient(api)
    api.dependency_overrides[get_sqlalchemy_session] = unreachable_postgres_session
    waiting = client.get('/ready')
    assert waiting.status_code == 503, show_status_and_response(waiting)

    api.dependency_overrides[get_sqlalchemy_session] = get_test_session
    answered = client.get('/ready')
    assert answered.status_code == 200, show_status_and_response(answered)

    api.dependency_overrides[get_sqlalchemy_session] = unreachable_postgres_session
    outage = client.get('/ready')
    assert outage.status_code == 200, show_status_and_response(outage)
