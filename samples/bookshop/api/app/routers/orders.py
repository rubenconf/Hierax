from fastapi import APIRouter, Depends

from ..database import get_db
from ..models import Book, Order, OrderLine, User
from ..payments import charge
from ..queue import send_later
from ..schemas import NewOrder
from ..security import current_user

router = APIRouter()


@router.get("")
def my_orders(user: User = Depends(current_user), db=Depends(get_db)):
    return db.query(Order).filter(Order.user_id == user.id).all()


@router.post("")
def buy(data: NewOrder, user: User = Depends(current_user), db=Depends(get_db)):
    books = db.query(Book).filter(Book.id.in_(data.books)).all()
    order = Order(user_id=user.id, address=data.address, total=sum(b.price for b in books))
    db.add(order)
    for b in books:
        db.add(OrderLine(order_id=order.id, book_id=b.id, units=1))
    charge(order.total)
    db.commit()
    send_later(user.email)
    return order
