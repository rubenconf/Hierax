import os

from fastapi import APIRouter, Depends, HTTPException
from jose import jwt

from ..database import get_db
from ..models import User
from ..passwords import matches
from ..schemas import SignIn

router = APIRouter()


@router.post("/login")
def sign_in(data: SignIn, db=Depends(get_db)):
    user = db.query(User).filter(User.email == data.email).first()
    if not user or not matches(data.password, user.password_hash):
        raise HTTPException(status_code=401)
    return {"token": jwt.encode({"sub": user.id}, os.environ["TOKEN_KEY"], algorithm="HS256")}
