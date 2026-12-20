"""User factory for generating test User objects.

Examples:
    # Basic creation
    user = UserFactory()

    # Batch creation
    users = UserFactory.create_batch(3)
"""

import factory

from life.models.user import DEFAULT_USER_PREFERENCES
from life.models.user import User

from .base import get_factory_session


class UserFactory(factory.alchemy.SQLAlchemyModelFactory):
    """Factory for creating User objects with predictable defaults."""

    class Meta:
        model = User
        sqlalchemy_session_factory = get_factory_session
        sqlalchemy_session_persistence = 'flush'

    name = factory.Sequence(lambda n: f'Test User {n + 1}')
    email = factory.Sequence(lambda n: f'testuser{n + 1}@test.com')
    preferences = factory.LazyFunction(DEFAULT_USER_PREFERENCES.copy)
