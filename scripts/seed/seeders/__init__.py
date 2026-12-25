"""Seed modules and execution order."""

from __future__ import annotations

import types

from scripts.seed.seeders import autofun
from scripts.seed.seeders import autotasks
from scripts.seed.seeders import books
from scripts.seed.seeders import boxes
from scripts.seed.seeders import coffee
from scripts.seed.seeders import cooking_techniques
from scripts.seed.seeders import countdowns
from scripts.seed.seeders import durations
from scripts.seed.seeders import events
from scripts.seed.seeders import habits
from scripts.seed.seeders import money_wasted
from scripts.seed.seeders import patterns
from scripts.seed.seeders import recipes
from scripts.seed.seeders import shopping
from scripts.seed.seeders import strains
from scripts.seed.seeders import tasks

# Parents before children, independent models first
SEED_ORDER: list[tuple[str, types.ModuleType]] = [
    ('tasks', tasks),
    ('habits', habits),
    ('books', books),
    ('coffee', coffee),
    ('events', events),
    ('countdowns', countdowns),
    ('autofun', autofun),
    ('autotasks', autotasks),
    ('money_wasted', money_wasted),
    ('durations', durations),
    ('patterns', patterns),
    ('boxes', boxes),
    ('recipes', recipes),
    ('cooking_techniques', cooking_techniques),
    ('strains', strains),
    ('shopping', shopping),
]
