import hashlib
import hmac


def matches(password: str, saved: str) -> bool:
    salt, digest = saved.split("$")
    found = hashlib.scrypt(password.encode(), salt=salt.encode(), n=16384, r=8, p=1).hex()
    return hmac.compare_digest(found, digest)
