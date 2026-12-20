from tests.test_data import articles
from tests.test_data import autofun
from tests.test_data import autotasks
from tests.test_data import books
from tests.test_data import boxes
from tests.test_data import coffee_beans
from tests.test_data import coffee_shops
from tests.test_data import cooking_techniques
from tests.test_data import countdowns
from tests.test_data import durations
from tests.test_data import events
from tests.test_data import habitcategories
from tests.test_data import money_wasted
from tests.test_data import patterns
from tests.test_data import recipes
from tests.test_data import shopping
from tests.test_data import strains
from tests.test_data import tasks
from tests.test_data import users

__all__ = [
    'articles',
    'autofun',
    'autotasks',
    'books',
    'coffee_beans',
    'coffee_shops',
    'boxes',
    # 'boxitems' - now inserted via Box.items relationship
    'cooking_techniques',
    'countdowns',
    'patterns',
    'durations',
    # 'duration_notes' - inserted via Duration.duration_notes relationship
    'events',
    'habitcategories',
    # 'habits' - now inserted via HabitCategory.habits relationship
    # 'habitscompleted' - now inserted via HabitCategory.completed_habits relationship
    'money_wasted',
    'recipes',
    'shopping',
    'strains',
    'tasks',
    'users',
]
