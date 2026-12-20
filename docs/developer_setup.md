# Developer Setup

## Prerequisites

- Docker Desktop
- [uv](https://docs.astral.sh/uv/) (Python package manager)

## Setup

```bash
git clone https://github.com/datapointchris/life.git
cd life/

# Install dependencies
uv sync

# Copy and fill in environment variables
cp .env.example .env
# Edit .env with your values

# Install pre-commit hooks
pre-commit install

# Start development environment
./ops/lifeops dev start
```

## Access

The page and the API share one origin, <http://127.0.0.1:5173/>, with the API under `/api/v1`.
`./ops/lifeops dev status` prints every address the stack publishes, each on 127.0.0.1.

## Secrets management

Production secrets are managed with SOPS + age. See `secrets/README.md` for details.

To edit production secrets:

```bash
# Requires age private key at ~/.config/sops/age/keys.txt
sops secrets/secrets.prod.enc.env
```
