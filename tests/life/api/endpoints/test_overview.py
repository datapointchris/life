import datetime as dt

from fastapi import status

from life import models
from tests.factories import ArticleFactory
from tests.factories import BookFactory
from tests.factories import CountdownFactory
from tests.factories import EventFactory
from tests.factories import HabitFactory
from tests.factories import TaskFactory
from tests.util import show_status_and_response


def overview(client, **params) -> dict:
    response = client.get('/overview', params={'timezone': 'UTC', **params})
    assert response.status_code == status.HTTP_200_OK, show_status_and_response(response)
    return response.json()


def names(rows: list[dict], key: str = 'name') -> list[str]:
    return [row[key] for row in rows]


def test_each_lane_keeps_its_rules_and_counts_past_the_cap(txn_api_logged_in):
    client, _ = txn_api_logged_in
    now = dt.datetime.now(dt.UTC)
    today = now.date()

    for name in ('First', 'Second', 'Third'):
        TaskFactory(name=name)
    TaskFactory(name='Done', completed=True)

    BookFactory(title='Reading', progress='reading', priority=1)
    for title, priority in (('Next', 2), ('Then', 3), ('Last', 4)):
        BookFactory(title=title, priority=priority)
    BookFactory(title='Wanted', ownership='to_purchase', priority=0)

    ArticleFactory(title='Current', save_date=now - dt.timedelta(days=900))
    for title, days_ago in (('Oldest', 400), ('Middle', 200), ('Newest', 1)):
        ArticleFactory(title=title, save_date=now - dt.timedelta(days=days_ago), is_current=False)
    recent = now - dt.timedelta(days=5)
    ArticleFactory(title='Read lately', archived=True, last_read_date=recent)
    ArticleFactory(title='Read long ago', archived=True, last_read_date=now - dt.timedelta(days=60))

    CountdownFactory(name='Gone', due_date=today - dt.timedelta(days=1))
    for name, days in (('Later', 9), ('Today', 0), ('Soon', 3)):
        CountdownFactory(name=name, due_date=today + dt.timedelta(days=days))

    EventFactory(name='Past', past=True, timezone='UTC')
    for name, days in (('Third show', 3), ('First show', 1), ('Second show', 2)):
        EventFactory(name=name, date=(now + dt.timedelta(days=days)).replace(tzinfo=None), timezone='UTC')

    document = overview(client, limit=2)

    assert document['schema_version'] == 5
    assert document['warnings'] == []
    assert (names(document['tasks']['items']), document['tasks']['total']) == (['First', 'Second'], 3)
    assert names(document['books']['reading'], 'title') == ['Reading']
    assert (names(document['books']['next_up'], 'title'), document['books']['next_up_total']) == (['Next', 'Then'], 3)
    articles = document['articles']
    assert articles['current']['title'] == 'Current'
    assert (names(articles['unread'], 'title'), articles['unread_total']) == (['Oldest', 'Middle'], 3)
    assert dt.datetime.fromisoformat(articles['last_read_at']) == recent
    assert articles['read_last_30_days'] == 1
    assert (names(document['countdowns']['items']), document['countdowns']['total']) == (['Today', 'Soon'], 3)
    assert (names(document['events']['items']), document['events']['total']) == (['First show', 'Second show'], 3)


def test_the_habit_board_is_listed_whole_with_its_checklists(txn_api_logged_in):
    client, session = txn_api_logged_in
    habits = [HabitFactory.create(name=name) for name in ('Stretch', 'Walk', 'Read')]
    session.add(models.HabitChecklistItem(habit_id=habits[0].id, name='Hamstrings', daily_target=2))
    session.flush()

    board = overview(client, limit=1)['habits']

    assert names(board['due_today']) == ['Stretch', 'Walk', 'Read']
    assert board['current_total'] == 3
    assert [checklist['habit_id'] for checklist in board['checklists']] == [habits[0].id]
