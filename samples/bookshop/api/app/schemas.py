from pydantic import BaseModel


class SignIn(BaseModel):
    email: str
    password: str


class NewBook(BaseModel):
    title: str
    price: float
    author_id: int


class NewReview(BaseModel):
    text: str
    stars: int


class NewOrder(BaseModel):
    books: list[int]
    address: str
