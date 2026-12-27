"""Write life's OpenAPI document to openapi.json at the repo's root, or check that the committed copy is current.

Each phone app's client is generated from this file, so CI fails where the routes changed and the file did not.
The app is built from tests/testing.env, whose values were made for the tests, so no database or secret is read.
The process environment overrides any of them, as it does for a test run.

    uv run python -m scripts.write_openapi_document           # writes openapi.json
    uv run python -m scripts.write_openapi_document --check   # exits 1 where openapi.json differs
"""

import argparse
import json
import sys
from pathlib import Path

import dotenv

REPO_ROOT = Path(__file__).resolve().parents[1]
DOCUMENT = REPO_ROOT / 'openapi.json'
TEST_ENVIRONMENT = REPO_ROOT / 'tests' / 'testing.env'


def render() -> str:
    dotenv.load_dotenv(TEST_ENVIRONMENT, override=False)
    # Imported after the environment loads, because importing the app reads its settings.
    from life.api.main import create_api
    from life.config import Settings

    return json.dumps(create_api(Settings()).openapi(), indent=2, ensure_ascii=False) + '\n'


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument('--check', action='store_true', help='exit 1 where the committed openapi.json differs, writing nothing')
    arguments = parser.parse_args()
    document = render()
    if not arguments.check:
        DOCUMENT.write_text(document)
        return 0
    if DOCUMENT.exists() and DOCUMENT.read_text() == document:
        return 0
    print('openapi.json differs from the routes, so run `task api-spec-write` and commit the file', file=sys.stderr)
    return 1


if __name__ == '__main__':
    sys.exit(main())
