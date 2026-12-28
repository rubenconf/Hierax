from core.orders import create
@app.route("/api/orders")
def orders(): return create()
@app.post("/api/notices")
def notices(): pass
