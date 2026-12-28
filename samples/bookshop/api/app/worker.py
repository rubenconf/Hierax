import os
import smtplib

from .queue import waiting


def run():
    while True:
        _, email = waiting.brpop("receipts")
        with smtplib.SMTP(os.environ["MAIL_HOST"], 1025) as mail:
            mail.sendmail("shop@example.com", email, "Thank you for your order")


if __name__ == "__main__":
    run()
