"""The web image's Caddyfile is the whole of production's routing: every path on life's hosts reaches it.

The dev and test stacks serve the page from Vite, so the e2e suite never runs it.
This runs it in the Caddy image the web image is built on, beside a stand-in API
that answers with the path and the Remote-User it was sent.

It needs a Docker daemon, so it is a pytest module. The bats suite runs on every
commit, and a commit that touches no Python has to pass where no daemon runs.
"""

import re
from collections.abc import Iterator

import httpx2
import pytest
from testcontainers.core.container import DockerContainer
from testcontainers.core.wait_strategies import HttpWaitStrategy

from tests.environment import REPO_ROOT

CADDYFILE_WITH_STAND_IN_API = """\
import /etc/caddy/Caddyfile.docker
:9000 {
	respond "api {path} remote-user={header.Remote-User}"
}
"""


def web_image_base() -> str:
    """The Caddy image that `web/Dockerfile` builds the web image on."""
    base = re.search(r'^FROM (caddy:\S+)', (REPO_ROOT / 'web/Dockerfile').read_text(), re.MULTILINE)
    assert base is not None, 'web/Dockerfile builds on a caddy image'
    return base[1]


@pytest.fixture(scope='module')
def web(tmp_path_factory: pytest.TempPathFactory) -> Iterator[httpx2.Client]:
    """A client of the Caddyfile's server, which serves a page, one built asset and one font."""
    site = tmp_path_factory.mktemp('site')
    (site / 'Caddyfile').write_text(CADDYFILE_WITH_STAND_IN_API)
    for path, content in {
        'index.html': '<html>the page</html>',
        'assets/index-abc123.js': 'built',
        'fonts/mono.woff2': 'font',
    }.items():
        file = site / 'srv' / path
        file.parent.mkdir(parents=True, exist_ok=True)
        file.write_text(content)

    # Copied in rather than bound, because a daemon in its own container resolves a bind's source in its own filesystem.
    # A copied directory lands under its destination by its own name, so srv goes to /.
    container = (
        DockerContainer(web_image_base())
        .with_exposed_ports(8080)
        .with_env('LIFE_API_UPSTREAM', '127.0.0.1:9000')
        .with_copy_into_container(REPO_ROOT / 'web/Caddyfile.docker', '/etc/caddy/Caddyfile.docker')
        .with_copy_into_container(site / 'Caddyfile', '/etc/caddy/Caddyfile')
        .with_copy_into_container(site / 'srv', '/')
        .with_command(['caddy', 'run', '--config', '/etc/caddy/Caddyfile', '--adapter', 'caddyfile'])
        .waiting_for(HttpWaitStrategy(8080))
    )
    with container:
        address = f'http://{container.get_container_host_ip()}:{container.get_exposed_port(8080)}'
        with httpx2.Client(base_url=address) as client:
            yield client


@pytest.mark.parametrize(
    ('path', 'remote_user'),
    [
        ('/api/v1/tasks', 'admin@example.com'),
        ('/health', ''),
        ('/.well-known/oauth-protected-resource', ''),
    ],
)
def test_the_apis_paths_reach_the_api_and_only_api_keeps_the_edges_identity_headers(web: httpx2.Client, path: str, remote_user: str):
    response = web.get(path, headers={'Remote-User': 'admin@example.com'})
    assert response.text == f'api {path} remote-user={remote_user}'


def test_every_other_path_is_the_page_never_cached_under_productions_csp(web: httpx2.Client):
    response = web.get('/tasks/42')
    assert response.text == '<html>the page</html>'
    assert response.headers['Cache-Control'] == 'no-cache, no-store, must-revalidate'
    assert response.headers['Content-Security-Policy'].startswith("default-src 'self';")


def test_a_built_asset_is_cached_a_year_and_a_name_no_release_holds_answers_404(web: httpx2.Client):
    assert web.get('/assets/index-abc123.js').headers['Cache-Control'] == 'public, max-age=31536000, immutable'
    assert web.get('/assets/index-gone.js').status_code == 404


def test_the_projects_page_forwards_to_the_projects_app(web: httpx2.Client):
    response = web.get('/projects/7')
    assert response.status_code == 301
    assert response.headers['Location'] == 'https://projects.ichrisbirch.com/projects/7'
