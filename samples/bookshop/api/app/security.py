import os

from fastapi import Depends, HTTPException
from fastapi.security import OAuth2PasswordBearer
from jose import JWTError, jwt

from .database import get_db
from .models import User

bearer = OAuth2PasswordBearer(tokenUrl="/api/login")


def current_user(token: str = Depends(bearer), db=Depends(get_db)):
    try:
        data = jwt.decode(token, os.environ["TOKEN_KEY"], algorithms=["HS256"])
    except JWTError:
        raise HTTPException(status_code=401)
    return db.query(User).filter(User.id == data["sub"]).one()


def admin(user: User = Depends(current_user)):
    if user.role != "admin":
        raise HTTPException(status_code=403)
    return user
