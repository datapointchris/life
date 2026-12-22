# Development Environment Troubleshooting

This document covers issues related to setting up and maintaining the development environment for the Life project.

## Initial Setup Issues

### Python Version Compatibility

**Problem:** Wrong Python version installed or being used.

**Symptoms:**

- `Python version not supported` errors
- Package installation failures
- Syntax errors with modern Python features

**Resolution:**

1. **Verify Python version:**

```bash
uv run python --version
uv run which python  # Verify correct Python binary
```

`requires-python` in `pyproject.toml` is the oldest version that the project accepts.

1. **Install correct Python version:**

```bash
# macOS with Homebrew
brew install python@3.14

# Ubuntu/Debian
sudo apt update
sudo apt install python3.14 python3.14-venv

# Or let uv manage it
uv python install 3.14
```

### UV Package Manager Setup

**Problem:** UV not installed or not working correctly.

**Installation:**

```bash
# Install UV
pip install uv

# Verify installation
uv --version

# Update UV
pip install --upgrade uv
```

**Common UV Issues:**

1. **Cache corruption:**

```bash
# Clear UV cache
uv cache clean

# Reinstall dependencies
rm uv.lock
uv sync
```

1. **Virtual environment issues:**

```bash
# Recreate virtual environment
rm -rf .venv
uv sync
```

### Docker Setup Problems

**Problem:** Docker not installed or not working properly.

**Basic Docker Setup:**

```bash
# Verify Docker installation
docker --version
docker compose --version

# Test Docker functionality
docker run hello-world

# Check Docker daemon status
docker info
```

**Common Docker Issues:**

1. **Permission issues on Linux:**

```bash
# Add user to docker group
sudo usermod -aG docker $USER

# Log out and back in, or restart
```

1. **Docker daemon not running:**

```bash
# Start Docker service (Linux)
sudo systemctl start docker
sudo systemctl enable docker

# macOS - Start Docker Desktop application
```

## Environment Configuration Issues

### Environment Variables Not Loading

**Problem:** Application can't find required environment variables.

**Diagnosis:**

```bash
# Check if environment file exists
ls -la .env*

# Verify environment variables are loaded
docker exec life-dev-api env | grep -i postgres
```

**Resolution:**

1. **Create environment files:**

```bash
# Copy the example file; the tests carry their own in tests/testing.env
cp .env.example .env

# Edit with your values
vim .env
```

1. **Verify Docker Compose loads environment:**

```yaml
# docker-compose.dev.yml
services:
  api:
    env_file:
      - .env
    environment:
      - NODE_ENV=development
```

### Configuration Conflicts

**Problem:** Different configuration values between environments.

**Common Issues:**

1. **Database URL mismatches**
1. **API endpoint differences**
1. **Debug settings conflicts**

**Resolution:**

Every environment sets the same keys to its own values, and `get_settings()` in
`life/config.py` reads them. A test run reads only its process environment. Any
other process also loads `.env` where there is one, and a key already in the
process environment wins. Print what a process resolved:

```python
from life.config import get_settings

settings = get_settings()
print(settings.ENVIRONMENT, settings.postgres.host, settings.postgres.database)
```

## IDE and Editor Issues

### VS Code Extension Problems

**Problem:** Python extension not working or missing features.

**Resolution:**

1. **Install the Python extension:**

```bash
code --install-extension ms-python.python
```

1. **Configure Python interpreter:**

```json
// .vscode/settings.json
{
    "python.defaultInterpreterPath": "./.venv/bin/python"
}
```

### Import Resolution Issues

**Problem:** IDE can't find imports or shows false errors.

**Common Causes:**

1. **Wrong Python interpreter selected**
1. **Package not installed in editable mode**
1. **Missing `__init__.py` files**

**Resolution:**

```bash
# Install package in editable mode
uv sync

# Verify package is installed
uv run python -c "import life; print(life.__file__)"

# Check Python path
uv run python -c "import sys; print('\n'.join(sys.path))"
```

## Development Workflow Issues

### Git Configuration Problems

**Problem:** Git not configured or authentication issues.

**Setup:**

```bash
# Configure Git
git config --global user.name "Your Name"
git config --global user.email "your.email@example.com"

# Configure SSH key for GitHub
ssh-keygen -t ed25519 -C "your.email@example.com"
cat ~/.ssh/id_ed25519.pub  # Add to GitHub

# Test SSH connection
ssh -T git@github.com
```

### Pre-commit Hook Issues

**Problem:** Pre-commit hooks fail or don't run.

**Setup:**

```bash
# Install pre-commit
pip install pre-commit

# Install hooks
pre-commit install

# Run manually
pre-commit run --all-files

# Skip hooks if needed (emergency only)
git commit --no-verify
```

### Code Formatting Conflicts

**Problem:** Different formatting tools producing conflicting results.

**Resolution:**

Ruff formats and lints the Python here, and `[tool.ruff]` in `pyproject.toml`
holds its settings. Turn off any other Python formatter in the editor, then run
the two hooks that a commit runs:

```bash
pre-commit run ruff-format --all-files
pre-commit run ruff-check --all-files
```

## Performance and Resource Issues

### Slow Development Environment

**Problem:** Local development is slow or unresponsive.

**Common Causes:**

1. **Insufficient resources for Docker**
1. **Too many services running**
1. **Large log files**

**Resolution:**

1. **Optimize Docker resources:**

No compose file sets resource limits. Add them to `docker-compose.dev.yml` if
Docker is starving the host:

```yaml
# docker-compose.dev.yml
services:
  api:
    deploy:
      resources:
        limits:
          memory: 512M
        reservations:
          memory: 256M
```

1. **Selective service startup:**

```bash
# Bring up the whole dev stack
./ops/lifeops dev start

# Or one service and its health-check dependencies
docker compose --project-name life-dev -f docker-compose.dev.yml up api
```

`./ops/lifeops dev docker` prints the services.
`api` declares `depends_on` with `condition: service_healthy`,
so starting it brings up Postgres first.

1. **Clean up logs:**

Docker rotates each dev container's log itself, at the limits its `logging:` block
in `docker-compose.dev.yml` sets. Removing the containers deletes their logs:

```bash
# Keep a copy of one container's log, then remove the containers
docker logs life-dev-api > api.log 2>&1
./ops/lifeops dev stop
docker system prune -f
```

### Port Conflicts

**Problem:** Ports already in use by other applications.

**Diagnosis:**

```bash
# Check what's using specific port
lsof -i :8000
netstat -tulpn | grep :8000

# Kill process using port
kill -9 $(lsof -t -i:8000)
```

**Resolution:** stop whatever holds the port, or change the dev stack's host side
in `docker-compose.dev.yml`, which stands alone:

```yaml
services:
  api:
    ports:
      - "127.0.0.1:8010:8000"  # host port first
```

The dev origin `http://127.0.0.1:5173` is also written in `ops/lib/urls.sh`, and
`tests/urls.bats` fails when the two disagree. A test stack takes host ports
Docker picks, so it never takes one from the dev stack.

## Debugging and Troubleshooting Tools

### Development Debugging

**Enable Debug Mode:**

```python
# In your application
import logging

from life.config import get_settings

# Set up debug logging
logging.basicConfig(level=logging.DEBUG)
logger = logging.getLogger(__name__)

# Add debug prints. settings.postgres.db_uri holds the password, so log the host
settings = get_settings()
logger.debug(f"Environment: {settings.ENVIRONMENT}")
logger.debug(f"Database host: {settings.postgres.host}")
```

### Container Debugging

**Access container shell:**

```bash
# Get shell in running container
docker exec -it life-dev-api bash

# Or in a new container, when the api's own will not stay up
docker compose --project-name life-dev -f docker-compose.dev.yml run --rm api bash
```

### Network Debugging

**Test service connectivity:**

```bash
# Test from host to container
curl http://localhost:8000/health

# Test container to container
docker exec life-dev-api curl http://api:8000/health

# Check DNS resolution
docker exec life-dev-api getent hosts postgres
```

## Environment Validation Script

Create a validation script to check environment setup:

```python
#!/usr/bin/env python3
# scripts/validate_dev_env.py
"""
Development environment validation script.
Run this to verify your development setup is correct.
"""

import sys
import subprocess
import os
from pathlib import Path

def check_command(command: str, name: str) -> bool:
    """Check if a command is available."""
    try:
        result = subprocess.run(
            [command, "--version"],
            capture_output=True,
            text=True
        )
        if result.returncode == 0:
            print(f"✓ {name}: {result.stdout.strip()}")
            return True
    except FileNotFoundError:
        pass

    print(f"✗ {name}: Not found")
    return False

def check_file(filepath: str, name: str) -> bool:
    """Check if a file exists."""
    if Path(filepath).exists():
        print(f"✓ {name}: Found")
        return True
    else:
        print(f"✗ {name}: Missing")
        return False

def check_docker_compose() -> bool:
    """Check if Docker Compose services can start."""
    try:
        result = subprocess.run(
            ["docker", "compose", "-f", "docker-compose.dev.yml", "config", "--quiet"],
            capture_output=True,
            text=True
        )
        if result.returncode == 0:
            print("✓ Docker Compose: Configuration valid")
            return True
        else:
            print(f"✗ Docker Compose: Configuration error\n{result.stderr}")
            return False
    except Exception as e:
        print(f"✗ Docker Compose: {e}")
        return False

def main():
    """Run all validation checks."""
    print("🔍 Validating development environment...\n")

    checks = [
        # Core tools
        (lambda: check_command("python3", "Python"), "Python 3"),
        (lambda: check_command("uv", "UV Package Manager"), "UV"),
        (lambda: check_command("docker", "Docker"), "Docker"),
        (lambda: check_command("git", "Git"), "Git"),

        # Configuration files
        (lambda: check_file(".env", ".env file"), "Environment file"),
        (lambda: check_file("pyproject.toml", "pyproject.toml"), "Project config"),
        (lambda: check_file("docker-compose.dev.yml", "docker-compose.dev.yml"), "Docker Compose config"),

        # Docker validation
        (check_docker_compose, "Docker Compose validation"),
    ]

    passed = 0
    total = len(checks)

    for check_func, name in checks:
        if check_func():
            passed += 1
        print()

    # Summary
    print(f"📊 Validation Summary: {passed}/{total} checks passed")

    if passed == total:
        print("🎉 Development environment is ready!")
        return 0
    else:
        print("❌ Some issues need to be resolved before development")
        return 1

if __name__ == "__main__":
    sys.exit(main())
```

Run the validation script:

```bash
# Make executable
chmod +x scripts/validate_dev_env.py

# Run validation
./scripts/validate_dev_env.py
```

## Quick Setup Guide

For new developers, here's a quick setup checklist:

```bash
# 1. Clone repository
git clone https://github.com/username/life.git
cd life

# 2. Copy the environment file and fill it in
cp .env.example .env

# 3. Install UV
curl -LsSf https://astral.sh/uv/install.sh | sh

# 4. Install dependencies
uv sync

# 5. Start development environment
./ops/lifeops dev start

# 6. Check it came up
./ops/lifeops dev health

# 7. Run the suite
./ops/lifeops test run
```

## Common Development Commands

Keep these handy for daily development:

```bash
# Start development environment
./ops/lifeops dev start

# View logs
./ops/lifeops dev logs api

# Run tests
./ops/lifeops test run

# Access application shell
docker exec -it life-dev-api bash

# Install new package, then rebuild so the container picks it up
uv add package-name
./ops/lifeops dev rebuild --volumes

# Run database migrations
./ops/lifeops dev db init

# Format and lint
uv run ruff format life/
uv run ruff check --fix life/

# Stop all services, keeping the database
./ops/lifeops dev stop

# Clean up Docker resources
docker system prune -f

# Wipe the dev volumes, database included, then rebuild, migrate and seed
./ops/lifeops dev rebuild --volumes
```
