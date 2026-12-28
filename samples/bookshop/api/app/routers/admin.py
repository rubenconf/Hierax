from fastapi import APIRouter, Depends

from .. import security
from ..database import get_db
from ..models import Book, User
from ..schemas import NewBook

router = APIRouter()


@router.get("/customers")
def customers(db=Depends(get_db)):
    return db.query(User.id, User.name, User.email).all()


@router.post("/books", dependencies=[Depends(security.admin)])
def add_book(data: NewBook, db=Depends(get_db)):
    db.add(Book(title=data.title, price=data.price, author_id=data.author_id))
    db.commit()


@router.delete("/books/{book_id}")
def delete_book(book_id: int, db=Depends(get_db)):
    db.query(Book).filter(Book.id == book_id).delete()
    db.commit()
