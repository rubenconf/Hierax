from fastapi import APIRouter, Depends

from ..database import get_db
from ..models import Author, Book, Review
from ..schemas import NewReview

router = APIRouter()


@router.get("")
def list_books(db=Depends(get_db)):
    return db.query(Book).join(Author).order_by(Book.title).all()


@router.get("/{book_id}")
def show_book(book_id: int, db=Depends(get_db)):
    return {"book": db.get(Book, book_id), "reviews": db.query(Review).filter(Review.book_id == book_id).all()}


@router.post("/{book_id}/reviews")
def review_book(book_id: int, data: NewReview, db=Depends(get_db)):
    db.add(Review(book_id=book_id, text=data.text, stars=data.stars))
    db.commit()
