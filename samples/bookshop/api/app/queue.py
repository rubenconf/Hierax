import os

import redis

waiting = redis.from_url(os.environ["REDIS_URL"])


def send_later(email: str):
    waiting.lpush("receipts", email)
