# Test Data Management

This document explains how test data is organized, managed, and used in the life project testing infrastructure.

## Test Data Structure

The test data is organized into modules within the `tests.test_data` package, with each module responsible for providing data for a specific model or feature:

Each module typically contains:

- A `BASE_DATA` constant containing instances of the relevant model
- Additional test data constants for specific test scenarios
- Helper functions for creating or modifying test data

## Data Format

Test data is defined using direct model instantiation:

```python
from datetime import datetime
from life.models import Event

BASE_DATA: list[Event] = [
    Event(
        name='Event 1',
        date=datetime(2022, 10, 1, 10, 0).isoformat(),
        timezone='America/New_York',
        venue='Venue 1',
        url='https://example.com/event1',
        cost=10.0,
        attending=True,
        notes='Notes for Event 1',
    ),
    # More events...
]
```

A time value takes the kind its column stores. An event's `date` is a wall
clock, so it is naive and the `timezone` beside it names the clock. A moment
column carries an offset, as in `complete_date=datetime(2020, 4, 20, 3, 3,
tzinfo=UTC)` in `tests/test_data/tasks.py`. A `Date` column takes a `date`.

## Test Data Registry

The `get_test_data()` function in `tests/utils/database.py` is the registry of available test datasets. It maps each dataset's name to its model and its data. Its docstring says which child models carry no data of their own, because a parent's relationship inserts them.

## Data Management Functions

### Inserting Test Data

The `insert_test_data()` function inserts specific datasets into the database:

```python file=tests/utils/database.py element=insert_test_data label="insert_test_data"
def insert_test_data(*datasets):
    test_data = get_test_data()
    selected_datasets = [deepcopy(test_data[key]['data']) for key in datasets]

    with create_session(test_settings) as session:
        for data in selected_datasets:
            session.add_all(data)
        session.commit()
    for d in datasets:
        logger.info(f'inserted testing dataset: {d}')
```

### Deleting Test Data

The `delete_test_data()` function in the same file takes dataset names too. It deletes every row of each dataset's table and restarts the table's ID sequence. For `users` it keeps the login users and leaves the sequence as it is.

## Using Test Data in Fixtures

Test data is typically inserted and deleted using fixtures:

```python
@pytest.fixture(autouse=True)
def insert_testing_data():
    insert_test_data('tasks')
    yield
    delete_test_data('tasks')
```

This pattern ensures that:

1. The required test data is available before tests run
2. Test data is cleaned up after tests complete
3. Tests start with a consistent, known state

## Multiple Dataset Dependencies

For tests requiring multiple related datasets, you can insert them together:

```python
@pytest.fixture(autouse=True)
def insert_testing_data():
    insert_test_data('habitcategories', 'habits', 'habitscompleted')
    yield
    delete_test_data('habits', 'habitscompleted', 'habitcategories')
```

Note that when deleting related datasets, you must consider foreign key relationships and delete in the correct order.

## Login Users

Special handling exists for test login users:

```python
def get_test_login_users() -> list[dict]:
    """Return a list of test users for login testing."""
    return [
        {
            'name': 'Test Login Regular User',
            'email': 'testloginregular@testuser.com',
        },
        {
            'name': 'Test Login Admin User',
            'email': 'testloginadmin@testadmin.com',
        },
    ]
```

These users are:

1. Inserted once per test session via the `insert_users_for_login` fixture
2. Preserved when deleting user test data
3. Available for authentication in tests

## Best Practices for Test Data

1. **Keep test data minimal**: Include only the fields necessary for tests
2. **Use realistic values**: Test data should represent real-world scenarios
3. **Avoid dependencies**: When possible, make test data self-contained
4. **Document relationships**: When test data has dependencies, document them
5. **Consider database constraints**: Ensure test data satisfies database constraints
6. **Handle cleanup**: Always clean up test data after tests
7. **Use consistent IDs**: When IDs matter, use explicit, consistent IDs
8. **Reset sequences**: Reset ID sequences after deleting test data
