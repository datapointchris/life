from fastapi import status
from sqlalchemy import select
from sqlalchemy import update

from life import models
from life import schemas
from life.api.caller import caller
from tests.util import show_status_and_response

DEFAULT_USER_PREFERENCES = models.User.default_preferences()
REMOVED_USER_FIELDS = {'alternative_id', 'is_admin', 'last_login', 'password'}


def act_as(client, user):
    """Run the client's requests as `user`, until the fixture that made the client restores its overrides."""
    client.app.dependency_overrides[caller] = lambda: user
    return client


def test_get_user_me(txn_api_logged_in):
    client, _ = txn_api_logged_in
    response = client.get('/users/me')
    assert response.status_code == status.HTTP_200_OK, show_status_and_response(response)
    assert response.json()['name'] == 'Test Login Regular User'
    assert not REMOVED_USER_FIELDS & response.json().keys()


def get_pref_value(preferences, key):
    """Get the value of a nested key in a dictionary."""
    keys = key.split('.')
    value = preferences
    for k in keys:
        value = value.get(k)
    return value


def assert_preference_key_equal(preferences, default_preferences, key):
    pref_value = get_pref_value(preferences, key)
    default_pref_value = get_pref_value(default_preferences, key)
    assert pref_value == default_pref_value, f'Expected {key} to be {default_pref_value}, but got {pref_value}'


def test_update_user_simple_preferences_valid(txn_api_logged_in):
    client, _ = txn_api_logged_in
    new_preferences = {'theme_color': 'green', 'notifications': True}
    response = client.patch('/users/me/preferences', json=new_preferences)
    assert response.status_code == status.HTTP_200_OK
    assert not REMOVED_USER_FIELDS & response.json().keys()
    updated_user = schemas.User(**response.json())
    assert updated_user.preferences['theme_color'] == new_preferences['theme_color']
    assert updated_user.preferences['notifications'] == new_preferences['notifications']
    # Make sure defaults weren't erased
    key = 'box_packing.pages.all.view_type'
    assert_preference_key_equal(updated_user.preferences, DEFAULT_USER_PREFERENCES, key)
    key = 'tasks.pages.index.view_type'
    assert_preference_key_equal(updated_user.preferences, DEFAULT_USER_PREFERENCES, key)


def test_update_user_preferences_deep_nested_key(txn_api_logged_in):
    """Test updating user preferences with a deep nested key."""
    client, _ = txn_api_logged_in
    new_preferences = {'box_packing': {'pages': {'all': {'view_type': 'compact'}}}}
    response = client.patch('/users/me/preferences', json=new_preferences)
    assert response.status_code == status.HTTP_200_OK
    updated_user = schemas.User(**response.json())
    key = 'box_packing.pages.all.view_type'
    assert_preference_key_equal(updated_user.preferences, new_preferences, key)
    key = 'tasks.pages.index.view_type'
    assert_preference_key_equal(updated_user.preferences, DEFAULT_USER_PREFERENCES, key)


def test_update_user_preferences_invalid_key(txn_api_logged_in):
    """Test updating user preferences with an invalid key."""
    client, _ = txn_api_logged_in
    invalid_preferences = {'invalid_key': 'value'}
    response = client.patch('/users/me/preferences', json=invalid_preferences)
    assert response.status_code == status.HTTP_422_UNPROCESSABLE_CONTENT
    error_data = response.json()
    assert 'message' in error_data


def test_a_preference_retired_from_the_defaults_does_not_block_the_next_save(txn_api_logged_in):
    """A stored key the defaults dropped, as `autofun.task_priority` was, stays until the migration script moves it."""
    client, session = txn_api_logged_in
    email = 'testloginregular@testuser.com'
    stored = {'theme_color': 'green', 'retired_page': {'view_type': 'block'}, 'autofun': {'interval_days': 3, 'task_priority': 7}}
    # A Core update skips the model's validator, which is how a key the defaults later dropped sits in storage.
    session.execute(update(models.User).where(models.User.email == email).values(preferences=stored))
    act_as(client, session.scalars(select(models.User).where(models.User.email == email)).one())

    response = client.patch('/users/me/preferences', json={'timezone': 'America/New_York', 'autofun': {'interval_days': 5}})

    assert response.status_code == status.HTTP_200_OK, show_status_and_response(response)
    preferences = response.json()['preferences']
    assert preferences['timezone'] == 'America/New_York'
    assert preferences['autofun'] == {'interval_days': 5, 'task_priority': 7}
    assert preferences['retired_page'] == {'view_type': 'block'}


def test_update_user_preferences_invalid_value(txn_api_logged_in):
    """Test updating user preferences with invalid data."""
    client, _ = txn_api_logged_in
    invalid_preferences = {'theme': 'invalid_theme', 'notifications': True}
    response = client.patch('/users/me/preferences', json=invalid_preferences)
    assert response.status_code == status.HTTP_422_UNPROCESSABLE_CONTENT
    error_data = response.json()
    assert 'message' in error_data


def test_preferences_that_are_not_an_object_answer_422(txn_api_logged_in):
    client, _ = txn_api_logged_in
    response = client.patch('/users/me/preferences', json=['theme_color'])
    assert response.status_code == status.HTTP_422_UNPROCESSABLE_CONTENT
    assert response.json()['errors'][0]['loc'] == ['body']
