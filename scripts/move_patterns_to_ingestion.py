"""Move life's patterns into the content library, through ingestion's push.

Each pattern lands in ingestion as a typed note labeled `pattern`, under the
connector `life-patterns-import`, at the moment life recorded it. Ingestion
splits each note into its parts, `note/<hash>#<n>`, and hands each part to the
content library as a `note` on its `patterns` list. Once the library holds every
part of a pattern, this adds the alias `life/pattern/<id>` to the first part and
`life/pattern/<id>#<n>` to each later one. It then compares the parts' text,
joined in order, with the pattern's message.

    uv run python scripts/move_patterns_to_ingestion.py --limit 1
    uv run python scripts/move_patterns_to_ingestion.py --limit 1 --wait 30m
    uv run python scripts/move_patterns_to_ingestion.py --wait 2h --json

`--limit` takes the patterns with the lowest ids first. A second run lands no
new item. Each push carries the Idempotency-Key `life/pattern/<id>`, so
ingestion answers it with the note it landed first, and an alias the library
already holds changes no row. Each run counts the `note` entries on the
library's `patterns` list before its pushes and after its last pass, so a
second run shows the count unchanged.

A note's split is a model call, so a note waits at ingestion's topics stage
until that call runs. Each waiting pattern prints the dispatch it waits on.

It signs in through each CLI's `auth token`, and reads each service's address
from that CLI's config file, `$XDG_CONFIG_HOME/<cli>/config.toml`.

Exits 0 once every pattern it took is aliased and matches its message, 3 while
any still waits, and 1 where a service refused a request or a pattern's parts
differ from it.
"""

from __future__ import annotations

import argparse
import dataclasses as dc
import datetime as dt
import difflib
import json
import os
import re
import subprocess
import sys
import time
import tomllib
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path
from typing import Any

CONNECTOR = 'life-patterns-import'
LABEL = 'pattern'
LIBRARY_LIST = 'patterns'
PART_TYPE = 'note'
MAKER = 'life'

LIFE_CLI = 'life'
INGESTION_CLI = 'ingestion'
LIBRARY_CLI = 'content-library'

POLL_SECONDS = 15
REQUEST_TIMEOUT_SECONDS = 60
CLI_TIMEOUT_SECONDS = 120
ATTEMPTS = 3

EXIT_DONE = 0
EXIT_FAILED = 1
EXIT_WAITING = 3

# An item that reaches one of these phases in ingestion goes no further without a person.
STOPPED_PHASES = {'failed', 'dropped', 'review', 'archived'}
# A note that reaches one of these was placed whole, so it has no parts. A part reaches them on its way to the library.
PLACED_WHOLE_PHASES = {'placed', 'read', 'delivered'}

REPORT_SCHEMA_VERSION = 1


class Refused(Exception):
    """A service refused a request, or never answered one."""


def run_cli(*args: str) -> str:
    result = subprocess.run(list(args), capture_output=True, text=True, timeout=CLI_TIMEOUT_SECONDS, check=False)
    if result.returncode != 0:
        raise Refused(f'`{" ".join(args)}` exited {result.returncode}: {result.stderr.strip()}')
    return result.stdout


def configured_api(cli: str) -> str:
    base = os.environ.get('XDG_CONFIG_HOME') or str(Path.home() / '.config')
    path = Path(base) / cli / 'config.toml'
    try:
        api = tomllib.loads(path.read_text()).get('api', '')
    except FileNotFoundError:
        api = ''
    if not api:
        raise Refused(f'{path} names no api, so there is no {cli} service to call; log in with `{cli} auth login`')
    return str(api).rstrip('/')


@dc.dataclass
class Service:
    name: str
    api: str
    cli: str
    token: str = ''

    def sign_in(self) -> None:
        self.token = run_cli(self.cli, 'auth', 'token').strip()

    def call(self, method: str, path: str, body: Any = None, headers: dict[str, str] | None = None, missing_ok: bool = False) -> Any:
        """Send one request, retrying a lost or 5xx answer, which every request here may repeat safely.

        Each push carries its Idempotency-Key, each import names its whole state, and the rest read.
        """
        failure = ''
        for attempt in range(1, ATTEMPTS + 1):
            request = urllib.request.Request(self.api + path, method=method)
            request.add_header('Authorization', f'Bearer {self.token}')
            request.add_header('Accept', 'application/json')
            for name, value in (headers or {}).items():
                request.add_header(name, value)
            data = None
            if body is not None:
                data = json.dumps(body).encode()
                request.add_header('Content-Type', 'application/json')
            try:
                with urllib.request.urlopen(request, data=data, timeout=REQUEST_TIMEOUT_SECONDS) as response:
                    raw = response.read()
                    return json.loads(raw) if raw else None
            except urllib.error.HTTPError as error:
                text = error.read().decode(errors='replace')
                if error.code == 404 and missing_ok:
                    return None
                if error.code == 401 and attempt == 1:
                    self.sign_in()
                    continue
                failure = f'{self.name} answered {method} {path} with {error.code}: {refusal_message(text)}'
                if error.code < 500:
                    raise Refused(failure) from None
            except (urllib.error.URLError, TimeoutError) as error:
                failure = f'{self.name} gave no answer to {method} {path}: {error}'
            if attempt < ATTEMPTS:
                time.sleep(2**attempt)
        raise Refused(failure)


def refusal_message(text: str) -> str:
    try:
        body = json.loads(text)
    except json.JSONDecodeError:
        return text.strip()[:300]
    if isinstance(body, dict) and 'message' in body:
        return f'{body.get("code", "")}: {body["message"]}'
    return text.strip()[:300]


def item_path(key: str) -> str:
    """A key as one path segment, as ingestion's hand-over escapes it with url.PathEscape."""
    return '/api/v1/items/' + urllib.parse.quote(key, safe='')


@dc.dataclass
class Pattern:
    id: int
    message: str
    recorded_at: dt.datetime

    @property
    def idempotency_key(self) -> str:
        return f'life/pattern/{self.id}'

    def alias(self, n: int) -> str:
        """The first part takes the pattern's own name, so every reader of `life/pattern/<id>` finds it."""
        return self.idempotency_key if n == 1 else f'{self.idempotency_key}#{n}'


def read_patterns(limit: int | None) -> list[Pattern]:
    rows = json.loads(run_cli(LIFE_CLI, 'patterns', 'list', '--json') or '[]')
    patterns = [Pattern(id=int(r['id']), message=r['message'], recorded_at=instant(r['recorded_at'])) for r in rows]
    patterns.sort(key=lambda p: p.id)
    return patterns if limit is None else patterns[:limit]


def instant(raw: str) -> dt.datetime:
    moment = dt.datetime.fromisoformat(raw)
    if moment.tzinfo is None:
        raise ValueError(f'{raw!r} names no offset, so it is no instant')
    return moment


def normalized(text: str) -> str:
    """Text as the markdown extractor reads it: CRLF folded to LF, and trimmed."""
    return text.replace('\r\n', '\n').strip()


@dc.dataclass
class Part:
    n: int
    key: str
    alias: str
    rows_changed: int | None = None


@dc.dataclass
class Move:
    pattern: Pattern
    note_key: str = ''
    parts: list[Part] = dc.field(default_factory=list)
    state: str = 'waiting'
    detail: str = ''
    dispatch_id: str | None = None
    problems: list[str] = dc.field(default_factory=list)
    diff: str = ''

    def wait(self, detail: str, dispatch_id: str | None = None) -> None:
        self.state, self.detail, self.dispatch_id = 'waiting', detail, dispatch_id

    def fail(self, problem: str) -> None:
        self.state = 'failed'
        self.problems.append(problem)
        self.detail = '; '.join(self.problems)


def push(ingestion: Service, move: Move) -> None:
    body = {
        'connector': CONNECTOR,
        'text': move.pattern.message,
        'label': LABEL,
        'recorded_at': move.pattern.recorded_at.isoformat(),
    }
    answer = ingestion.call('POST', '/api/v1/items', body, headers={'Idempotency-Key': move.pattern.idempotency_key})
    items = (answer or {}).get('items') or []
    if len(items) != 1 or not str(items[0].get('key', '')).startswith('note/'):
        raise Refused(f'ingestion answered the push of pattern {move.pattern.id} with {answer!r}, not one note')
    move.note_key = items[0]['key']


def why_waiting(answer: dict[str, Any]) -> tuple[str, str | None]:
    """What an ingestion item waits on, as its waiting view or its first stage not done says, and the dispatch it waits on."""
    waiting = answer.get('waiting')
    if waiting:
        detail = f'waits at {waiting.get("stage")}: {waiting.get("reason")}'
        if waiting.get('last_error'):
            detail += f' (last error: {waiting["last_error"]})'
        return detail, waiting.get('dispatch_id')
    for progress in answer.get('progress') or []:
        if progress.get('state') != 'done':
            error = f': {progress["error"]}' if progress.get('error') else ''
            return f'its {progress.get("stage")} is {progress.get("state")}{error}', None
    return f'its phase is {answer["item"]["phase"]}', None


def read_list(library: Service) -> dict[str, dict[str, Any]]:
    """Each note entry on the library's patterns list, by its item's key."""
    entries: dict[str, dict[str, Any]] = {}
    after = ''
    while True:
        query = {'type': PART_TYPE} | ({'after': after} if after else {})
        page = library.call('GET', f'/api/v1/lists/{LIBRARY_LIST}?{urllib.parse.urlencode(query)}')
        for entry in page.get('entries') or []:
            entries[entry['key']] = entry
        after = page.get('next') or ''
        if not after:
            return entries


def read_parts(ingestion: Service, move: Move) -> list[tuple[Part, dict[str, Any]]] | None:
    """The note's parts in ingestion, once its split landed them, and None while it waits or where it stopped."""
    note = ingestion.call('GET', item_path(move.note_key))
    phase = note['item']['phase']
    if phase in STOPPED_PHASES:
        detail, _ = why_waiting(note)
        move.fail(f'the note {move.note_key} is {phase}, so it splits into no part ({detail})')
        return None
    if phase in PLACED_WHOLE_PHASES:
        move.fail(f'the note {move.note_key} is {phase}: it was placed whole, so it never splits')
        return None
    if phase != 'split':
        move.wait(*why_waiting(note))
        return None
    parts: list[tuple[Part, dict[str, Any]]] = []
    while True:
        n = len(parts) + 1
        key = f'{move.note_key}#{n}'
        answer = ingestion.call('GET', item_path(key), missing_ok=True)
        if answer is None:
            break
        parts.append((Part(n=n, key=key, alias=move.pattern.alias(n)), answer))
    if not parts:
        move.wait('the note reads split, and ingestion holds none of its parts yet')
        return None
    return parts


def advance(ingestion: Service, library: Service, move: Move, listed: dict[str, dict[str, Any]]) -> None:
    parts = read_parts(ingestion, move)
    if parts is None:
        return
    move.parts = [part for part, _ in parts]
    for part, answer in parts:
        if part.key in listed:
            continue
        phase = answer['item']['phase']
        detail, dispatch_id = why_waiting(answer)
        if phase in STOPPED_PHASES:
            move.fail(f"part {part.key} is {phase} in ingestion and not on the library's {LIBRARY_LIST} list ({detail})")
            return
        if phase in PLACED_WHOLE_PHASES:
            # The hand-over can land between this pass's list read and its read of the part.
            detail = f"its phase is {phase}, and this pass's read of the {LIBRARY_LIST} list does not hold it"
        move.wait(f'part {part.n} of {len(parts)}, {part.key}, {detail}', dispatch_id)
        return

    for part in move.parts:
        item = listed[part.key]['item']
        if item.get('type') != PART_TYPE:
            move.fail(f'{part.key} is a {item.get("type")} in the library, not a {PART_TYPE}')
        published = item.get('published_at')
        if not published or instant(published) != move.pattern.recorded_at:
            move.fail(f'{part.key} was published {published}, and the pattern was recorded {move.pattern.recorded_at.isoformat()}')

    for part in move.parts:
        body = {'maker': MAKER, 'arrived_at': move.pattern.recorded_at.isoformat(), 'aliases': [part.alias]}
        answer = library.call('PUT', item_path(part.key) + '/import', body)
        part.rows_changed = int(answer['rows_changed'])

    texts = []
    for part in move.parts:
        answer = library.call('GET', item_path(part.key))
        markdown = answer.get('markdown')
        if markdown is None:
            move.fail(f'the library answers {part.key} with no text')
            return
        texts.append(markdown)
    joined, message = normalized('\n\n'.join(texts)), normalized(move.pattern.message)
    if joined != message:
        move.diff = ''.join(
            difflib.unified_diff(
                (message + '\n').splitlines(keepends=True),
                (joined + '\n').splitlines(keepends=True),
                fromfile=f'life pattern {move.pattern.id}',
                tofile=f'library parts of {move.note_key}',
            )
        )
        move.fail("the parts' joined text differs from the pattern's message")
    if move.state == 'failed':
        return
    rows = sum(part.rows_changed or 0 for part in move.parts)
    noun = 'part' if len(move.parts) == 1 else 'parts'
    move.state, move.dispatch_id = 'done', None
    move.detail = f'{len(move.parts)} {noun} aliased, rows changed: {rows}, text matches'


def parse_wait(raw: str) -> float:
    match = re.fullmatch(r'(\d+)([smh]?)', raw.strip())
    if not match:
        raise argparse.ArgumentTypeError(f'{raw!r} is no duration, such as 90s, 30m or 2h')
    return int(match.group(1)) * {'': 1, 's': 1, 'm': 60, 'h': 3600}[match.group(2)]


def summary_line(move: Move) -> str:
    dispatch = f' (dispatch {move.dispatch_id})' if move.dispatch_id else ''
    return f'pattern {move.pattern.id}  {move.note_key or "-"}  {move.state}: {move.detail}{dispatch}'


def report(moves: list[Move], before: int, after: int) -> dict[str, Any]:
    return {
        'schema_version': REPORT_SCHEMA_VERSION,
        'library_note_entries': {'before': before, 'after': after},
        'patterns': [
            {
                'id': m.pattern.id,
                'recorded_at': m.pattern.recorded_at.isoformat(),
                'note_key': m.note_key,
                'state': m.state,
                'detail': m.detail,
                'dispatch_id': m.dispatch_id,
                'parts': [{'key': p.key, 'alias': p.alias, 'rows_changed': p.rows_changed} for p in m.parts],
                'diff': m.diff or None,
            }
            for m in moves
        ],
    }


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument('--limit', type=int, help='Move only this many patterns, lowest ids first')
    parser.add_argument(
        '--wait', type=parse_wait, default=0.0, help='Read again every 15s until every pattern ends or this passes, such as 30m'
    )
    parser.add_argument('--json', action='store_true', help="Print the run's report as JSON to stdout")
    parser.add_argument('--ingestion-api', help="Ingestion's address (default: the api in ingestion's config file)")
    parser.add_argument('--library-api', help="The content library's address (default: the api in content-library's config file)")
    args = parser.parse_args()
    if args.limit is not None and args.limit < 1:
        parser.error('--limit takes 1 or more')

    try:
        ingestion = Service('ingestion', (args.ingestion_api or configured_api(INGESTION_CLI)).rstrip('/'), INGESTION_CLI)
        library = Service('the content library', (args.library_api or configured_api(LIBRARY_CLI)).rstrip('/'), LIBRARY_CLI)
        moves = [Move(pattern=p) for p in read_patterns(args.limit)]
        ingestion.sign_in()
        library.sign_in()
        before = len(read_list(library))
        for move in moves:
            push(ingestion, move)
    except Refused as error:
        print(f'move_patterns_to_ingestion: {error}', file=sys.stderr)
        return EXIT_FAILED
    print(f'patterns pushed to ingestion as {CONNECTOR}: {len(moves)}', file=sys.stderr)

    deadline = time.monotonic() + args.wait
    printed: dict[int, str] = {}
    after = before
    while True:
        try:
            ingestion.sign_in()
            library.sign_in()
            listed = read_list(library)
            after = len(listed)
            for move in moves:
                if move.state == 'waiting':
                    advance(ingestion, library, move, listed)
        except Refused as error:
            print(f'move_patterns_to_ingestion: {error}', file=sys.stderr)
            return EXIT_FAILED
        for move in moves:
            line = summary_line(move)
            if printed.get(move.pattern.id) != line:
                print(line, file=sys.stderr)
                printed[move.pattern.id] = line
        if all(m.state != 'waiting' for m in moves) or time.monotonic() >= deadline:
            break
        time.sleep(POLL_SECONDS)

    for move in moves:
        if move.diff:
            print(move.diff, file=sys.stderr)
    counts = {state: sum(m.state == state for m in moves) for state in ('done', 'waiting', 'failed')}
    print(
        f'patterns: {len(moves)}, done {counts["done"]}, waiting {counts["waiting"]}, failed {counts["failed"]}. '
        f"{PART_TYPE} entries on the library's {LIBRARY_LIST} list: {before} before the pushes, {after} after",
        file=sys.stderr,
    )
    if args.json:
        json.dump(report(moves, before, after), sys.stdout, indent=2)
        print()
    if counts['failed']:
        return EXIT_FAILED
    return EXIT_WAITING if counts['waiting'] else EXIT_DONE


if __name__ == '__main__':
    sys.exit(main())
