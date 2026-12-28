from fastapi import FastAPI

from .routers import admin, books, login, orders

app = FastAPI(title="Bookshop")
app.include_router(login.router, prefix="/api")
app.include_router(books.router, prefix="/api/books")
app.include_router(orders.router, prefix="/api/orders")
app.include_router(admin.router, prefix="/api/admin")
