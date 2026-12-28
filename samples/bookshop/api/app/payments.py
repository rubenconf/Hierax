import os

import requests


def charge(total):
    requests.post(
        "https://api.stripe.com/v1/payment_intents",
        headers={"Authorization": f"Bearer {os.environ['STRIPE_KEY']}"},
        data={"amount": int(total * 100), "currency": "eur"},
        timeout=10,
    )
