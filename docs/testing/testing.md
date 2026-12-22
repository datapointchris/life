# Testing Guide

This document provides a high-level overview of the testing system in the life project. For more detailed information, please refer to the specific documentation files linked below.

## Comprehensive Testing Documentation

We now have detailed documentation for the testing infrastructure:

1. [Testing Overview](overview.md) - The big picture of the testing infrastructure
2. [Test Fixtures](fixtures.md) - Documentation of available test fixtures and their usage
3. [Test Data Management](test_data.md) - How test data is organized and managed
4. [Test Environment Configuration](environment.md) - Details of the test environment setup
5. [Writing Tests](writing_tests.md) - Guide to writing effective tests

## Running Tests

```bash
./ops/lifeops test run
./ops/lifeops test run tests/life/api/endpoints/test_habits.py -v
```

Each pytest session starts its own Postgres and removes it when it
ends, so nothing needs starting first. The e2e suite is
`./ops/lifeops test e2e`, which starts this checkout's test stack if it is down.
[Test Environment](environment.md) covers both.

`test run` exports `LIFE_ENVIRONMENT=testing` itself, so nothing is needed from the
shell.

Running pytest by hand, leave `LIFE_ENVIRONMENT` unset. `detect_environment` in
`life/config.py` returns `testing` when pytest is in `sys.modules`. An
`LIFE_ENVIRONMENT` already exported in your shell outranks that check, and every
test calling `get_settings()` directly then gets that environment's settings.

`test_settings` is not a defense against this. It sets `settings.ENVIRONMENT` on the copy
it builds, never on the cached object `get_settings()` returns.
[Testing Configuration](test_configuration.md) covers what it does override.

### No host names to resolve

Neither stack needs an `/etc/hosts` entry. The dev stack serves
`http://127.0.0.1:5173`, and a test stack serves `http://127.0.0.1:<port>` on a
port Docker picks. pytest calls the API in-process.

### `pytest-xdist`

It is not installed. Under it, each worker would run the session fixture and
start its own Postgres, so workers would never share a database.
