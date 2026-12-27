import datetime as dt
import enum
import json
from pathlib import Path
from typing import Any

from sqlalchemy import DateTime
from sqlalchemy import Identity
from sqlalchemy import Integer
from sqlalchemy import Text
from sqlalchemy.dialects.postgresql import JSONB
from sqlalchemy.orm import Mapped
from sqlalchemy.orm import mapped_column
from sqlalchemy.orm import validates
from sqlalchemy_json import mutable_json_type

from life.database.base import Base
from life.iana_zone import refuse_unknown_zone

MutableJSONB = mutable_json_type(dbtype=JSONB, nested=True)


class AppView(enum.StrEnum):
    BLOCK = 'block'
    COMPACT = 'compact'


# The web app's themes.json defines every theme and font, so one it adds is a valid preference with no change here.
THEMES_FILE = Path(__file__).resolve().parents[2] / 'web' / 'src' / 'composables' / 'themes.json'
THEMES = json.loads(THEMES_FILE.read_text())
THEME_IDS = tuple(theme['id'] for theme in THEMES['themes'])
FONT_IDS = tuple(font['id'] for font in THEMES['fonts'])

PREFERENCE_VALUE_CHECKS: dict[str, tuple[str, ...]] = {
    'view_type': tuple(view.value for view in AppView),
    'theme_color': THEME_IDS,
    'font_family': FONT_IDS,
}


def refuse_unknown_zone_preference(value: object) -> None:
    """Null is a zone nobody has chosen yet, which the web app fills from the browser."""
    if value is None:
        return
    if not isinstance(value, str):
        raise ValueError(f"Invalid value for 'timezone'. Expected an IANA timezone name, got {value!r}.")
    refuse_unknown_zone(value)


PREFERENCE_VALIDATORS = {'timezone': refuse_unknown_zone_preference}

# Only a user who has never opened the web app has no zone preference.
CALENDAR_FALLBACK_ZONE = 'UTC'

DEFAULT_USER_PREFERENCES = {
    'theme_color': THEMES['defaultTheme'],
    'font_family': THEMES['defaultFont'],
    'custom_accent_hue': THEMES['defaultAccentHue'],
    'dashboard_widgets': [
        {
            'id': 'w-tasks-priority',
            'widgetType': 'tasks-priority',
            'col': 0,
            'row': 0,
            'colSpan': 4,
            'rowSpan': 6,
            'minColSpan': 3,
            'minRowSpan': 4,
        },
        {
            'id': 'w-countdowns',
            'widgetType': 'countdowns',
            'col': 4,
            'row': 0,
            'colSpan': 4,
            'rowSpan': 4,
            'minColSpan': 2,
            'minRowSpan': 4,
        },
        {
            'id': 'w-events',
            'widgetType': 'events',
            'col': 8,
            'row': 0,
            'colSpan': 4,
            'rowSpan': 6,
            'minColSpan': 3,
            'minRowSpan': 4,
        },
        {
            'id': 'w-habits',
            'widgetType': 'habits',
            'col': 4,
            'row': 4,
            'colSpan': 4,
            'rowSpan': 6,
            'minColSpan': 3,
            'minRowSpan': 4,
        },
    ],
    'sidebar_order': [
        '/',
        '/dashboard',
        '/autotasks',
        '/books',
        '/box-packing',
        '/countdowns',
        '/durations',
        '/events',
        '/habits',
        '/money-wasted',
        '/projects',
        '/tasks',
    ],
    'dark_mode': True,
    'notifications': False,
    'timezone': None,
    'dashboard_layout': [
        ['tasks_priority', 'countdowns', 'events'],
        ['habits', 'brainlog', 'devlog'],
    ],
    'box_packing': {
        'pages': {
            'all': {'view_type': AppView.BLOCK},
            'index': {'view_type': AppView.BLOCK},
            'edit': {'view_type': AppView.BLOCK},
            'orphans': {'view_type': AppView.BLOCK},
            'search': {'view_type': AppView.BLOCK},
        },
    },
    'tasks': {
        'pages': {
            'index': {'view_type': AppView.COMPACT},
            'todo': {'view_type': AppView.COMPACT},
            'completed': {'view_type': AppView.COMPACT},
            'search': {'view_type': AppView.COMPACT},
        },
    },
    'autofun': {
        'interval_days': 7,
        'max_concurrent': 1,
        'task_window_days': 30,
    },
    'events': {
        'pages': {
            'index': {'view_type': AppView.COMPACT},
        },
    },
}


def changed_preferences(stored: dict, updated: dict) -> dict:
    """The part of `updated` that differs from `stored`, at every depth."""
    changed = {}
    for key, value in updated.items():
        if key not in stored:
            changed[key] = value
        elif isinstance(value, dict) and isinstance(stored[key], dict):
            inner = changed_preferences(stored[key], value)
            if inner:
                changed[key] = inner
        elif value != stored[key]:
            changed[key] = value
    return changed


class User(Base):
    __tablename__ = 'users'

    @staticmethod
    def default_preferences():
        return DEFAULT_USER_PREFERENCES

    id: Mapped[int] = mapped_column(Integer, Identity(always=True), primary_key=True)
    name: Mapped[str] = mapped_column(Text, unique=False, nullable=False)
    email: Mapped[str] = mapped_column(Text, unique=True, nullable=False)
    created_on: Mapped[dt.datetime] = mapped_column(DateTime(timezone=True), default=lambda: dt.datetime.now(dt.UTC))
    preferences: Mapped[Any] = mapped_column(MutableJSONB, index=False, unique=False, default=default_preferences)

    def _validate_preferences(self, updated_preferences: dict, preferences=DEFAULT_USER_PREFERENCES):
        """Validate if the preference exists and the value is valid."""
        for key, value in updated_preferences.items():
            if key not in preferences:
                raise ValueError(f"Invalid preference: '{key}'. Expected one of {list(preferences.keys())}.")

            current_pref = preferences[key]
            if isinstance(current_pref, dict) and isinstance(value, dict):
                # Recurse into nested dictionaries
                self._validate_preferences(value, current_pref)
            elif key in PREFERENCE_VALUE_CHECKS:
                valid_values = list(PREFERENCE_VALUE_CHECKS[key])
                if value not in valid_values:
                    raise ValueError(f"Invalid value for '{key}'. Expected one of {valid_values}, got '{value}'.")
            elif key in PREFERENCE_VALIDATORS:
                PREFERENCE_VALIDATORS[key](value)

        return updated_preferences

    @validates('preferences')
    def validate_preferences(self, key, updated_preferences: dict):
        """Validate what an assignment changes, and leave the keys it keeps as stored.

        A key retired from the defaults stays in storage until the preferences
        migration script prunes or transfers it. Validating the whole tree would
        refuse every save that never touched that key.

        Must use secondary private method to avoid recursively calling the validates decorator, which will reset the preferences and check
        for sub preferences at top level.
        """
        self._validate_preferences(changed_preferences(self.preferences or {}, updated_preferences))
        return updated_preferences

    @staticmethod
    def dot_preference_to_nested_dict(dot_key: str, value: Any) -> dict:
        """Create a nested dictionary from a dot-separated key.

        Args:
            dot_key (str): The dot-separated key.
            value (Any): The value to set.

        Returns:
            dict: A nested dictionary representing the dot-separated key.

        Example:
            ```
            dot_key = "tasks.pages.index.view_type"
            value = "grid"
            result = _convert_dot_separated_prefernce_to_nested_dict(dot_key, value)
            print(result)
            >>> {'tasks': {'pages': {'index': {'view_type': 'grid'}}}}
            ```
        """
        if not dot_key:
            return {}
        keys = dot_key.split('.')
        nested_dict = value
        for key in reversed(keys):
            nested_dict = {key: nested_dict}
        return nested_dict

    def get_preference(self, dot_key: str, default: Any = None) -> Any:
        """Get a preference value with automatic fallback to DEFAULT_USER_PREFERENCES.

        Args:
            dot_key: Dot-separated path like 'tasks.pages.todo.view_type'
            default: Override default (uses DEFAULT_USER_PREFERENCES if None)

        Returns:
            User's preference value, or default from DEFAULT_USER_PREFERENCES

        Example:
            # User has custom theme_color but not tasks preferences
            user.preferences = {'theme_color': 'red'}

            user.get_preference('theme_color')  # Returns 'red' (user's value)
            user.get_preference('tasks.pages.todo.view_type')  # Returns 'compact' (from defaults)
            user.get_preference('unknown.key')  # Returns None
            user.get_preference('unknown.key', default='fallback')  # Returns 'fallback'
        """
        keys = dot_key.split('.')

        # Try user's preferences first
        value = self.preferences
        for key in keys:
            if isinstance(value, dict) and key in value:
                value = value[key]
            else:
                value = None
                break

        if value is not None:
            return value

        # Use explicit default if provided
        if default is not None:
            return default

        # Fall back to DEFAULT_USER_PREFERENCES
        default_value: Any = DEFAULT_USER_PREFERENCES
        for key in keys:
            if isinstance(default_value, dict) and key in default_value:
                default_value = default_value[key]
            else:
                return None
        return default_value

    @property
    def calendar_zone(self) -> str:
        """The IANA zone this user's days are read in: the preference, else UTC."""
        return self.get_preference('timezone') or CALENDAR_FALLBACK_ZONE

    def __repr__(self):
        return f'User(name={self.name}, email={self.email}, created_on={self.created_on})'
