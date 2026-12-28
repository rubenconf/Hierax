<?php

use App\Http\Controllers as C;
use App\Http\Controllers\{OrderController, ProductController as Prod};
use Illuminate\Support\Facades\Route;

Route::get('/', [C\HomeController::class, 'index'])->name('start');
Route::view('notice-legal', 'legal');
// Route::get('/commented', [Prod::class, 'index']);
/* Route::get('/commented2', fn () => 1); */
Route::resource('products', Prod::class)->only(['index', 'show']);

Route::middleware(['auth', 'check'])->prefix('orders')->name('orders.')->group(function () {
    Route::get('/', [OrderController::class, 'index'])->name('index');
    Route::post('/', [OrderController::class, 'store'])->name('store');
    Route::controller(OrderController::class)->group(function () {
        Route::delete('{order}', 'destroy')->can('delete', 'order')->name('destroy');
    });
    Route::get('public', fn () => 'ok')->withoutMiddleware('auth');
});
Route::group(['prefix' => 'admin', 'middleware' => ['auth', 'can:admin']], function () {
    Route::get('users', 'AdminController@users');
});
Route::match(['get', 'post'], 'contact', C\ContactController::class);
foreach (['a', 'b'] as $x) {
    Route::get('dynamic/'.$x, fn () => $x);
}
require __DIR__.'/extra.php';
Route::middleware('internal')->prefix('internal')->group(function () {
    Route::apiResource('categories', C\CategoryController::class, ['only' => ['store', 'destroy']]);
});
Route::fallback([C\HomeController::class, 'nothing']);
