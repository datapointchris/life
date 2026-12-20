from life.models import User

BASE_DATA: list[User] = [
    User(
        name='Regular User 1',
        email='regular_user_1@gmail.com',
    ),
    User(
        name='Regular User 2',
        email='regular.user.2@hotmail.com',
    ),
    User(
        name='Admin User',
        email='admin@admin.com',
    ),
]
