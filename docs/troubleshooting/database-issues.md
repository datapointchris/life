# Database Troubleshooting

This document covers database-related issues encountered during development, testing, and deployment of the Life project.

## Connection Issues

### Database Connection Refused

**Problem:** Application cannot connect to PostgreSQL database.

**Error Messages:**

- `psycopg.OperationalError: connection to server at "localhost" (127.0.0.1) port 5432 refused`
- `FATAL: database "life" does not exist`
- `FATAL: role "life" does not exist`

**Common Causes and Solutions:**

### 1. Wrong Database Host

```bash
# Wrong: Using localhost in containerized environment
POSTGRES_HOST=localhost

# Correct: Using Docker service name
POSTGRES_HOST=postgres
```

### 2. Database Service Not Ready

Add health checks to docker-compose:

```yaml
services:
  postgres:
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U ${POSTGRES_USER}"]
      interval: 30s
      timeout: 10s
      retries: 5
      start_period: 30s

  api:
    depends_on:
      postgres:
        condition: service_healthy
```

### 3. Missing Database or User

```sql
-- Connect as superuser and create database/user
CREATE USER life WITH PASSWORD 'password';
CREATE DATABASE life OWNER life;
GRANT ALL PRIVILEGES ON DATABASE life TO life;
```

### Schema and Table Issues

**Problem:** Tables or schemas don't exist.

**Error Messages:**

- `psycopg.errors.InvalidSchemaName: schema "habits" does not exist`
- `sqlalchemy.exc.ProgrammingError: (psycopg.errors.UndefinedTable) relation "users" does not exist`

**Resolution:**

### 1. Run Database Migrations

```bash
./ops/lifeops dev db init
```

Testing needs no equivalent. pytest runs against a private Postgres of its own,
which its session setup migrates to head before the fixtures run. So a new
migration reaches the suite without a restart. The test stack is a separate
database, and every `testing start`, `restart` and `rebuild` migrates it to head.

### 2. Do Not Create the Schema by Hand

A migration creates any schema it writes into. Nothing creates schemas ahead of
alembic, so a migration that assumes one exists fails on a fresh database and
passes on yours.

`e1f2a3b4c5d6_add_coffee_tables` is the pattern to copy. It issues the
`CREATE SCHEMA` itself before creating tables in it.

A `does not exist` error for a schema means the migration that should create it
does not, and the fix belongs in that migration.

### 3. Reset a Corrupt Test Database

```bash
./ops/lifeops testing stop && ./ops/lifeops testing start
```

The test Postgres keeps its data on tmpfs, so stopping the container empties it
and starting it initializes it again. Never repair it with `psql`, an alembic
stamp, or raw SQL. If that sequence cannot recover it, that is a CLI bug worth
fixing rather than working around.

## Migration Issues

### Alembic Migration Failures

**Problem:** Database migrations fail to run or create inconsistent state.

**Common Issues:**

#### 1. Migration Revision Conflicts

```bash
# Error: Multiple heads in migration history
FAILED: Multiple head revisions are present for given argument 'head'

# Resolution: Merge migration heads
uv run alembic merge -m "merge migration heads" head_1 head_2
uv run alembic upgrade head
```

#### 2. Missing Migration Dependencies

```bash
# Error: Can't locate revision identified by 'abc123'
# Resolution: Check migration file exists and revision ID is correct
ls life/alembic/versions/
```

#### 3. Manual Schema Changes

```bash
# If manual changes were made, mark as current
uv run alembic stamp head

# Or create new migration from current state
uv run alembic revision --autogenerate -m "sync with manual changes"
```

### Schema Synchronization

**Problem:** Development and test databases have different schemas.

**Resolution:**

```bash
./ops/lifeops testing stop && ./ops/lifeops testing start
```

That empties the tmpfs database, brings it back up and initializes it. The
initialization migrates it to head.

Dev is the persistent side, so it drifts rather than the test database:

```bash
./ops/lifeops dev db init
```

## Performance Issues

### Slow Query Performance

**Problem:** Database queries are slow, causing application timeouts.

**Diagnosis:**

```sql
-- Enable query logging in PostgreSQL
ALTER SYSTEM SET log_statement = 'all';
ALTER SYSTEM SET log_min_duration_statement = 100;  -- Log queries > 100ms
SELECT pg_reload_conf();

-- Check for missing indexes
SELECT schemaname, tablename, attname, n_distinct, correlation
FROM pg_stats
WHERE schemaname = 'habits'
ORDER BY n_distinct DESC;
```

**Resolution:**

#### 1. Add Database Indexes

```sql
-- Create indexes for frequently queried columns
CREATE INDEX CONCURRENTLY idx_habits_category_id ON habits.habits(category_id);
CREATE INDEX CONCURRENTLY idx_completed_completion_date ON habits.completed(completion_date);
```

#### 2. Optimize SQLAlchemy Queries

```python
from sqlalchemy import select

# Bad: N+1 query problem
for habit in session.scalars(select(Habit)).all():
    print(habit.category.name)  # Separate query for each habit

# Good: Use joinedload to eager load relationships
from sqlalchemy.orm import joinedload

query = select(Habit).options(joinedload(Habit.category))
for habit in session.scalars(query).all():
    print(habit.category.name)  # No additional queries
```

### Connection Pool Issues

**Problem:** Application runs out of database connections.

**Error Messages:**

- `QueuePool limit of size 20 overflow 10 reached`
- `remaining connection slots are reserved for non-replication superuser connections`

**Resolution:**

#### 1. Configure Connection Pool

```python
# In database configuration
from sqlalchemy import create_engine

from life.config import get_settings

engine = create_engine(
    get_settings().postgres.db_uri,
    pool_size=10,          # Maximum persistent connections
    max_overflow=20,       # Additional overflow connections
    pool_timeout=30,       # Timeout for getting connection
    pool_recycle=1800,     # Recycle connections every 30 minutes
    pool_pre_ping=True     # Validate connections before use
)
```

#### 2. Ensure Proper Connection Cleanup

```python
# Use context managers for database sessions
from sqlalchemy import select
from sqlalchemy.orm import sessionmaker

from life.config import get_settings
from life.database.session import create_session
from life.database.session import get_db_engine

# Good: Automatic cleanup
def habits_in_category(category_id: int):
    with create_session(get_settings()) as session:
        return session.scalars(select(Habit).filter(Habit.category_id == category_id)).all()
    # Session automatically closed

# Bad: Manual cleanup required
def habits_in_category_bad(category_id: int):
    session = sessionmaker(bind=get_db_engine(get_settings()))()
    try:
        return session.scalars(select(Habit).filter(Habit.category_id == category_id)).all()
    finally:
        session.close()  # Easy to forget!
```

## Data Integrity Issues

### Foreign Key Constraint Violations

**Problem:** Data operations fail due to referential integrity constraints.

**Error Messages:**

- `psycopg.errors.ForeignKeyViolation: insert or update on table "habits" violates foreign key constraint`
- `psycopg.errors.UniqueViolation: duplicate key value violates unique constraint`

**Resolution:**

#### 1. Check Data Dependencies

```sql
-- Verify referenced records exist
SELECT id, name FROM habits.categories WHERE id = 123;

-- Check for constraint violations
SELECT * FROM habits.habits WHERE category_id NOT IN (SELECT id FROM habits.categories);
```

#### 2. Handle Dependencies in Code

```python
# Ensure the category exists before creating the habit
from life.config import get_settings
from life.database.session import create_session
from life.models import Habit, HabitCategory

def create_habit(category_id: int, name: str) -> int:
    with create_session(get_settings()) as session:
        # Verify the category exists
        category = session.get(HabitCategory, category_id)
        if not category:
            raise ValueError(f"Habit category {category_id} does not exist")

        # Create habit
        habit = Habit(name=name, category_id=category_id, is_current=True)
        session.add(habit)
        session.commit()
        return habit.id
```

### Data Corruption Issues

**Problem:** Database contains inconsistent or corrupted data.

**Diagnosis:**

```sql
-- Check for data inconsistencies
SELECT
    h.id, h.category_id, c.id AS actual_category_id
FROM habits.habits h
LEFT JOIN habits.categories c ON h.category_id = c.id
WHERE c.id IS NULL;

-- Verify constraints
SELECT conname, contype FROM pg_constraint WHERE contype = 'f';
```

**Resolution:**

```bash
# Back up the dev database before repairs; life-backups/ is gitignored
mkdir -p life-backups
docker exec life-dev-postgres pg_dump -U postgres life > life-backups/before-repair.sql

# Refresh the statistics and rebuild the indexes. Each statement has its own -c,
# because Postgres refuses VACUUM inside the transaction that one -c makes of several
docker exec life-dev-postgres psql -U postgres -d life \
  -c 'VACUUM ANALYZE' \
  -c 'REINDEX DATABASE life'
```

### Database Reset: Stale Connections

**Problem:** API returns 500 with `relation "users" does not exist` (or similar) after running `db reset` — applies to both `lifeops dev db reset` and `lifeops testing db reset`.

**Cause:** `db reset` drops every non-system schema with `CASCADE` and recreates everything from alembic migrations. The running API container's SQLAlchemy connection pool holds connections that still point at the old, now-dropped schema objects.

**Resolution:**

- **Testing:** pytest never connects to the test stack, so the stack API's pool goes stale only after `lifeops testing db reset`. A new migration needs no reset, because every start, restart and rebuild migrates the stack's database to head. Only use `lifeops testing db reset` when the schema is corrupt or a migration was edited after it was applied — and restart the containers afterward (`lifeops testing stop && lifeops testing start`).
- **Dev:** After `lifeops dev db reset`, restart the API container so the pool re-establishes (`lifeops dev restart`, or `docker restart life-dev-api`).

## Environment-Specific Issues

### Development vs Production Differences

**Problem:** Database works in development but fails in production.

**Common Causes:**

#### 1. Environment Variable Differences

Development loads a `.env`, and `.env.example` lists every required key. Tests
load the committed `tests/testing.env`. A key present in one file and absent
from another is the usual cause. Production's pods take every key from the
cluster, as [Production on k3s](../production-on-k3s.md) says.

```bash
rg -i postgres .env .env.example tests/testing.env
```

#### 2. PostgreSQL Version Drift

Every compose file pins `postgres:16-alpine`, and the `Dockerfile` installs the
matching `postgresql-client-16`. That client comes from the PostgreSQL project's
apt repository rather than Debian's.

A version mismatch means one of those pins was changed alone. `pg_dump` from a
client older than the server refuses to run, which is where it usually
surfaces.

#### 3. Missing Extensions

```sql
-- Check installed extensions
SELECT * FROM pg_extension;

-- Install required extensions
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
```

### SSL Connection Issues

**Problem:** SSL connection errors in production.

**Error Messages:**

- `FATAL: SSL connection is required`
- `SSL error: certificate verify failed`

**Resolution:**

```python
# Update connection string for SSL
db_uri = "postgresql://user@host:5432/db?sslmode=require"

# For development with self-signed certificates
db_uri = "postgresql://user@host:5432/db?sslmode=require&sslcert=client.crt&sslkey=client.key&sslrootcert=ca.crt"
```

## Backup and Recovery

### Database Backup Issues

**Problem:** Unable to create or restore database backups.

**Backup Creation:**

These act on the dev stack's Postgres and write to `life-backups/` in the
checkout, which is gitignored.

```bash
mkdir -p life-backups

# Create backup with custom format
docker exec life-dev-postgres pg_dump -U postgres -d life --format=custom \
  > life-backups/life_$(date +%Y%m%d_%H%M%S).dump

# Create SQL backup
docker exec life-dev-postgres pg_dump -U postgres -d life \
  > life-backups/life_$(date +%Y%m%d_%H%M%S).sql
```

**Backup Restoration:**

Restore into a new database beside `life`, so the one in use stays as it is:

```bash
docker exec life-dev-postgres createdb -U postgres life_restored

# Restore from custom format
docker exec -i life-dev-postgres pg_restore -U postgres -d life_restored \
  < life-backups/life_20231201_120000.dump

# Or restore from SQL
docker exec -i life-dev-postgres psql -U postgres -d life_restored \
  < life-backups/life_20231201_120000.sql
```

## Monitoring and Diagnosis

### Database Health Checks

Create a database health check script:

```python
# scripts/db_health_check.py
import sys
from life.config import get_settings
from life.database.session import create_session
from sqlalchemy import text

def check_database_health():
    """Comprehensive database health check."""
    checks = []

    try:
        with create_session(get_settings()) as session:
            # Test basic connectivity
            session.execute(text("SELECT 1"))
            checks.append(("Connection", "OK"))

            # Check table existence
            result = session.execute(text("""
                SELECT COUNT(*) FROM information_schema.tables
                WHERE table_schema = 'public'
            """))
            table_count = result.scalar()
            checks.append(("Tables", f"{table_count} tables"))

            # Check recent activity
            result = session.execute(text("SELECT COUNT(*) FROM users"))
            user_count = result.scalar()
            checks.append(("Users", f"{user_count} users"))

            # Check for locks
            result = session.execute(text("""
                SELECT COUNT(*) FROM pg_locks
                WHERE NOT granted
            """))
            lock_count = result.scalar()
            checks.append(("Blocked Queries", f"{lock_count} blocked"))

    except Exception as e:
        print(f"Database health check failed: {e}")
        return False

    # Print results
    print("Database Health Check Results:")
    for check, result in checks:
        print(f"  {check}: {result}")

    return True

if __name__ == "__main__":
    if not check_database_health():
        sys.exit(1)
```

### Performance Monitoring

```sql
-- Monitor active connections
SELECT
    state,
    COUNT(*) as connection_count,
    MAX(now() - state_change) as max_duration
FROM pg_stat_activity
WHERE state IS NOT NULL
GROUP BY state;

-- Check slow queries
SELECT
    query,
    calls,
    total_time,
    mean_time,
    rows
FROM pg_stat_statements
ORDER BY mean_time DESC
LIMIT 10;

-- Monitor database size
SELECT
    schemaname,
    tablename,
    pg_size_pretty(pg_total_relation_size(schemaname||'.'||tablename)) as size
FROM pg_tables
WHERE schemaname = 'public'
ORDER BY pg_total_relation_size(schemaname||'.'||tablename) DESC;
```

## Prevention Checklist

Database management best practices:

- [ ] Use health checks in Docker Compose
- [ ] Pin PostgreSQL version in containers
- [ ] Run migrations in controlled manner
- [ ] Monitor connection pool usage
- [ ] Regular backup validation
- [ ] Set up query performance monitoring
- [ ] Document schema changes
- [ ] Test migrations on copy of production data
- [ ] Use transactions for data modifications
- [ ] Implement proper error handling for database operations
