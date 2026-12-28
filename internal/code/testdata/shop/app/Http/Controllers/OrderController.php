<?php
namespace App\Http\Controllers;
use App\Http\Requests\OrderRequest;
use App\Models\Order;
use App\Services\Payments;
class OrderController {
    public function __construct(private Payments $payments) {}
    public function index() { return Order::where('x', 1)->get(); }
    public function store(OrderRequest $request)
    {
        $order = Order::create($request->validated());
        $this->payments->charge($order);
    }
    public function destroy(Order $order) { $order->delete(); }
}
